// Real browser/Go integration test. Uses a disposable anonymous profile; never
// prints signed media URLs or playback credentials. Requires installed Brave.
import { spawn } from 'node:child_process';
import { mkdtemp, readFile, writeFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
const root = path.resolve(import.meta.dirname, '..');
const profile = await mkdtemp(path.join(tmpdir(), 'bd-youtube-'));
const brave = spawn('C:/Program Files/BraveSoftware/Brave-Browser/Application/brave.exe', [...(process.env.BD_BROWSER_VISIBLE ? [] : ['--headless=new']), '--disable-gpu', '--no-first-run', '--autoplay-policy=no-user-gesture-required', '--remote-debugging-port=0', `--user-data-dir=${profile}`, 'about:blank'], { windowsHide: true, stdio: 'ignore' });
const wait = ms => new Promise(r => setTimeout(r, ms));
let ws;
try {
 let port;
 for(let n=0;n<150;n++) { try { port=(await readFile(path.join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]; break; } catch { await wait(100); } }
 if(!port) throw Error('Brave no inició');
 const tabs=await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
 ws=new WebSocket(tabs[0].webSocketDebuggerUrl); await new Promise((r,j)=>{ws.onopen=r;ws.onerror=j});
 const pending=new Map(); let seq=0, captured; const requests=new Map();
 ws.onmessage=event=>{const m=JSON.parse(event.data); if(m.id) { const p=pending.get(m.id); pending.delete(m.id); m.error?p?.reject(Error(m.error.message)):p?.resolve(m.result); }
  if(m.method==='Network.requestWillBeSent') { const r=m.params.request; if(r.method==='POST'&&r.url.includes('.googlevideo.com/videoplayback')&&r.url.includes('sabr=1')&&r.postDataEntries?.length) requests.set(m.params.requestId,r); }
  if(m.method==='Network.loadingFinished' && requests.has(m.params.requestId) && m.params.encodedDataLength>65536) captured=requests.get(m.params.requestId);
 };
 const call=(method,params={})=>new Promise((resolve,reject)=>{const id=++seq;pending.set(id,{resolve,reject});ws.send(JSON.stringify({id,method,params}));});
 await call('Network.enable');
 await call('Page.navigate',{url:process.env.BD_YOUTUBE_TEST_URL||'https://www.youtube.com/watch?v=V7q1jN7k5lg'});
 let player;
 for(let n=0;n<95;n++) {
  await wait(1000);
  const result=await call('Runtime.evaluate',{expression:'JSON.stringify(document.querySelector("#movie_player")?.getPlayerResponse?.())',returnByValue:true});
  if(result.result.value) player=JSON.parse(result.result.value);
  if(captured&&player?.videoDetails?.videoId&&n>70) break;
 }
 if(!captured||!player?.streamingData?.adaptiveFormats) throw Error('No hay contexto de reproducción SABR');
 const playback=await call('Runtime.evaluate',{expression:'JSON.stringify((()=>{const v=document.querySelector("video");return {time:v?.currentTime,ready:v?.readyState,duration:v?.duration,paused:v?.paused,buffered:v?.buffered.length?v.buffered.end(v.buffered.length-1):0,error:v?.error?.message,player:document.querySelector("#movie_player")?.getPlayerState?.()}})())',returnByValue:true});console.log('Playback state',playback.result.value);
 const formats=player.streamingData.adaptiveFormats.map(f=>({itag:f.itag,lastModified:f.lastModified,xtags:f.xtags||'',mimeType:f.mimeType,qualityLabel:f.qualityLabel||'',bitrate:f.bitrate||0,width:f.width||0,height:f.height||0,fps:f.fps||0}));
 function proto(buffer) { const fields=[]; let o=0; const vint=()=>{let n=0n,shift=0n,b;do{b=buffer[o++];n|=BigInt(b&127)<<shift;shift+=7n;}while(b&128);return Number(n)}; while(o<buffer.length){const tag=vint();let value;if((tag&7)===0)value=vint();else if((tag&7)===2){const n=vint();value=buffer.subarray(o,o+n);o+=n;}else{o+=(tag&7)===1?8:4;}fields.push([tag>>>3,value]);}return fields;}
 const tokenSize=r=>{try { const b=Buffer.concat(r.postDataEntries.map(p=>Buffer.from(p.bytes,'base64')));const sc=proto(b).find(x=>x[0]===19)?.[1];return sc?proto(sc).find(x=>x[0]===2)?.[1]?.length||0:0;}catch{return -1;}};
 console.log('Playback request token lengths', [...requests.values()].map(tokenSize));
 captured=[...requests.values()].filter(r=>tokenSize(r)>20).at(-1)||captured;
 console.log('Selected playback token length',tokenSize(captured)); console.log('Playback headers',Object.keys(captured.headers),'query keys',[...new URL(captured.url).searchParams.keys()]);
 const capture={userAgent:captured.headers["User-Agent"]||"Mozilla/5.0",videoId:player.videoDetails.videoId,url:captured.url,body:Buffer.concat(captured.postDataEntries.map(p=>Buffer.from(p.bytes,'base64'))).toString('base64'),formats};
 const capturePath=path.join(profile,'capture.json'); await writeFile(capturePath,JSON.stringify(capture),{mode:0o600});
 console.log(JSON.stringify({videoId:capture.videoId,formats:formats.length,bodyBytes:Buffer.from(capture.body,'base64').length}));
 const test=spawn('D:/BROKENDOWNLOADER/tools/go/bin/go.exe',['test','-count=1','-run','^TestSABRBrowserDownload$','-v','-timeout','360s','./internal/engine'],{cwd:root,windowsHide:true,stdio:'inherit',env:{...process.env,BD_SABR_CAPTURE:capturePath,BD_YOUTUBE_TEST_OUTPUT:path.join(root,'dist/qa-evidence/youtube-sabr.mp4')}});
 const result=await new Promise(r=>test.on('exit',r)); process.exitCode=result||0;
} finally {
 ws?.close(); brave.kill(); await wait(1000);
 // profile was generated by mkdtemp and contains only this test's data.
 await rm(profile,{recursive:true,force:true,maxRetries:5,retryDelay:500}).catch(()=>{});
}
