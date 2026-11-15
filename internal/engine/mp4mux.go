package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Eyevinn/mp4ff/mp4"
)

type cancelWriter struct {
	ctx context.Context
	io.Writer
}

func (w cancelWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.Writer.Write(p)
}

func muxMP4(ctx context.Context, video, audio, output string) error {
	var inputs []*os.File
	defer func() {
		for _, f := range inputs {
			f.Close()
		}
	}()
	var files []*mp4.File
	var lengths []uint64
	for i, name := range []string{video, audio} {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		inputs = append(inputs, f)
		parsed, err := mp4.DecodeFile(f, mp4.WithDecodeMode(mp4.DecModeLazyMdat))
		if err != nil {
			return err
		}
		if parsed.IsFragmented() {
			normalized := filepath.Join(filepath.Dir(output), fmt.Sprintf("part.%04d", i+3))
			w, err := os.OpenFile(normalized, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			err = mp4.Defragment(parsed, f, cancelWriter{ctx, w})
			closeErr := w.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			f, err = os.Open(normalized)
			if err != nil {
				return err
			}
			inputs = append(inputs, f)
			parsed, err = mp4.DecodeFile(f, mp4.WithDecodeMode(mp4.DecModeLazyMdat))
			if err != nil {
				return err
			}
		}
		if parsed.Moov == nil || parsed.Moov.Mvhd == nil || parsed.Moov.Mvhd.Timescale == 0 || len(parsed.Moov.Traks) != 1 || parsed.Mdat == nil {
			return errors.New("MP4 de entrada sin una pista válida")
		}
		stat, err := f.Stat()
		if err != nil {
			return err
		}
		lengths = append(lengths, uint64(stat.Size()))
		files = append(files, parsed)
		// Keep the input handle corresponding to each selected file for the copy below.
		if i == 0 {
			video = f.Name()
		} else {
			audio = f.Name()
		}
	}
	moov := &mp4.MoovBox{}
	mvhd := files[0].Moov.Mvhd
	mvhd.Version, mvhd.NextTrackID = 1, 3
	moov.AddChild(mvhd)
	co64s := []*mp4.Co64Box{}
	for i, parsed := range files {
		track := parsed.Moov.Traks[0]
		if track.Tkhd == nil || track.Mdia == nil || track.Mdia.Hdlr == nil || track.Mdia.Minf == nil || track.Mdia.Minf.Stbl == nil {
			return errors.New("metadatos MP4 incompletos")
		}
		want := "vide"
		if i == 1 {
			want = "soun"
		}
		if track.Mdia.Hdlr.HandlerType != want {
			return errors.New("tipo de pista MP4 incompatible")
		}
		stbl := track.Mdia.Minf.Stbl
		if stbl.Saio != nil || stbl.Saiz != nil {
			return errors.New("pista MP4 protegida")
		}
		co64 := &mp4.Co64Box{}
		if stbl.Co64 != nil {
			co64.ChunkOffset = append(co64.ChunkOffset, stbl.Co64.ChunkOffset...)
		} else if stbl.Stco != nil {
			for _, offset := range stbl.Stco.ChunkOffset {
				co64.ChunkOffset = append(co64.ChunkOffset, uint64(offset))
			}
		} else {
			return errors.New("pista MP4 sin tabla de posiciones")
		}
		for n, b := range stbl.Children {
			if b.Type() == "stco" || b.Type() == "co64" {
				stbl.Children[n] = co64
			}
		}
		stbl.Stco, stbl.Co64 = nil, co64
		co64s = append(co64s, co64)
		scale := uint64(parsed.Moov.Mvhd.Timescale)
		track.Tkhd.Duration = track.Tkhd.Duration/scale*uint64(mvhd.Timescale) + track.Tkhd.Duration%scale*uint64(mvhd.Timescale)/scale
		track.Tkhd.TrackID, track.Tkhd.Version = uint32(i+1), 1
		if track.Edts != nil {
			for _, elst := range track.Edts.Elst {
				elst.Version = 1
				for n := range elst.Entries {
					duration := elst.Entries[n].SegmentDuration
					elst.Entries[n].SegmentDuration = duration/scale*uint64(mvhd.Timescale) + duration%scale*uint64(mvhd.Timescale)/scale
				}
			}
		}
		mvhd.Duration = max(mvhd.Duration, track.Tkhd.Duration)
		moov.AddChild(track)
	}
	ftyp := files[0].Ftyp
	if ftyp == nil {
		return errors.New("MP4 sin cabecera de contenedor")
	}
	base := ftyp.Size() + moov.Size() + 16
	for i, co64 := range co64s {
		mdat := files[i].Mdat
		for n, offset := range co64.ChunkOffset {
			if offset < mdat.StartPos+mdat.HeaderSize() || offset >= mdat.StartPos+mdat.Size() {
				return errors.New("posición de muestra MP4 fuera del archivo")
			}
			co64.ChunkOffset[n] = base + offset
		}
		base += lengths[i]
	}
	out, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	w := cancelWriter{ctx, out}
	if err = ftyp.Encode(w); err != nil {
		return err
	}
	if err = moov.Encode(w); err != nil {
		return err
	}
	var header [16]byte
	binary.BigEndian.PutUint32(header[:4], 1)
	copy(header[4:8], "mdat")
	binary.BigEndian.PutUint64(header[8:], 16+lengths[0]+lengths[1])
	if _, err = w.Write(header[:]); err != nil {
		return err
	}
	for _, name := range []string{video, audio} {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		_, err = io.CopyBuffer(w, f, make([]byte, 128*1024))
		f.Close()
		if err != nil {
			return err
		}
	}
	return out.Close()
}
