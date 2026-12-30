// Source ranges belong to the shot. A split produces two independent clip
// instances and never changes the time base of the effects on either one.
function shotRanges(shots,fps,duration){
  if(!Array.isArray(shots)||!shots.length)throw Error('No shots in this take.');
  const ranges=new Map();
  let cursor=0;
  for(const s of shots){
    if(!s.id||ranges.has(s.id)||!Number.isFinite(s.seconds)||s.seconds<=0)throw Error('Invalid or duplicate shot in take.');
    ranges.set(s.id,{start:cursor,end:cursor+s.seconds});cursor+=s.seconds;
  }
  // The container can include one start frame and an AAC tail.
  if(duration<cursor-.5/fps||duration>cursor+1/fps+.025)
    throw Error('Movie length mismatch. Expected '+Math.round(cursor*fps)+' frames. Use the matching movie and film.');
  return ranges;
}
function retarget(old,info,a){
  if(info.fps!==old.fps)throw Error('The new frame rate differs. Your current edit was kept.');
  const ranges=shotRanges(info.shots,old.fps,a.duration);
  const output=clone(old);
  for(const c of output.clips){
    if(!c.shot)continue;
    const r=ranges.get(c.shot);
    if(!r||!Number.isFinite(c.shotStart)||c.liveShot||c.surfaces?.length)
      throw Error('Cannot safely replace '+c.title+'. Your current edit was kept.');
    const delta=r.start-c.shotStart;
    const whole=Math.abs(c.out-c.shotEnd)<1e-6;
    if(c.in+delta>=r.end-1e-6||(!whole&&c.out+delta>r.end+1e-6))
      throw Error(c.title+' is shorter than the edit. Adjust the trim first. Your edit was kept.');
    c.name=a.name;c.in+=delta;c.out=whole?r.end:c.out+delta;
    c.shotStart=r.start;c.shotEnd=r.end;
    for(const key of c.keys||[])key.time+=delta;
    for(const o of [...c.objects||[],...c.poses||[]])for(const k of o.keys||[])k.time+=delta;
    if(c.fxStart!==undefined){c.fxStart+=delta;c.fxEnd+=delta}
    if(info.stemPrefix){
      c.stemPrefix=info.stemPrefix;c.dialogueGain??=100;c.effectsGain??=100;
    }else{
      if(c.dialogueGain!==undefined&&(c.dialogueGain!==100||c.effectsGain!==100))throw Error('The new take has no separate stems. Keep this mix or render with the local launcher.');
      delete c.dialogueGain;delete c.effectsGain;delete c.stemPrefix;
    }
  }
  output.needsRender=false;
  return output;
}
// Hash bounded chunks, then the digest list. Files stay disk-backed.
const mediaHashes=new WeakMap();
async function mediaHash(blob){
  if(!mediaHashes.has(blob)){
    const parts=[],size=4*1024*1024;
    for(let i=0;i<blob.size;i+=size){
      const data=await blob.slice(i,i+size).arrayBuffer();
      parts.push(new Uint8Array(await crypto.subtle.digest('SHA-256',data)));
    }
    const hash=await crypto.subtle.digest('SHA-256',await new Blob(parts).arrayBuffer());
    mediaHashes.set(blob,toBase64(new Uint8Array(hash)));
  }
  return mediaHashes.get(blob);
}
async function verifyMedia(refs,name,blob){
  const ref=refs?.find(r=>r.name===name);
  if(ref&&(blob.size!==ref.size||await mediaHash(blob)!==ref.hash))
    throw Error('Different content for '+name+'. Relink the original file in a fresh editor.');
}
function usedMedia(p){
  const names=new Set((p.cues||[]).map(t=>t.name));
  for(const c of p.clips){
    if(!c.stage)names.add(c.name);
    for(const key of ['plate','overlay','track'])if(c[key])names.add(c[key]);
    if(c.dialogueGain!==undefined){names.add((c.stemPrefix||'')+'Dialogue.wav');names.add((c.stemPrefix||'')+'Effects.wav')}
  }
  return [...names];
}
function deliveryErrors(){
  const errors=[];
  if(project.needsRender)errors.push('Render the changed 3D performance before delivery.');
  if(!project.clips.length)errors.push('Add a picture clip first.');
  for(const name of usedMedia(project))if(!library.has(name))errors.push('Relink '+name+' by importing its original file.');
  const fits=(name,end)=>{const a=library.get(name);return !a||a.kind==='photo'||a.model||(!a.el.error&&a.duration+.5/project.fps>=end)};
  for(const c of project.clips){
    if(!fits(c.name,c.out)||c.track&&!fits(c.track,c.trackIn+duration(c)))
      errors.push(c.title+' exceeds its source. Trim or replace it.');
  }
  for(const t of cues()){
    if(!fits(t.name,t.source+t.length))errors.push(t.name+' exceeds its source.');
    if(t.start+t.length>total()+.001)errors.push(t.name+' extends beyond the edit. Trim or remove it.');
  }
  return [...new Set(errors)];
}
function toBase64(bytes){
  let text='';
  for(let i=0;i<bytes.length;i+=16384)text+=String.fromCharCode(...bytes.subarray(i,i+16384));
  return btoa(text);
}
// A portable file is a length-prefixed manifest followed by unchanged blobs.
// File.slice keeps large movies and stems disk-backed when a user reopens it.
async function collectProject(p=clone(project)){
  const records=[],chunks=[];
  for(const name of usedMedia(p)){
    const a=library.get(name);
    if(!a?.blob)throw Error('Relink '+name+' before collecting this project.');
    records.push({name,kind:a.kind,hash:await mediaHash(a.blob),size:a.blob.size,type:a.blob.type,stem:!!a.stem,take:!!a.take,generated:!!a.generated});
    chunks.push(a.blob);
  }
  const shots=[];
  const eligible=p.clips.filter(c=>canEditShot(c)||c.liveShot);
  for(const id of new Set(eligible.map(c=>c.liveShot||c.shot))){
    const shot=boot.layers?.shots.find(s=>s.id===id);
    if(!shot)throw Error('Missing live mesh for '+id);
    const blob=shot.blob||new Blob([bytes64(shot.model)]);
    shots.push({id,first:shot.first,frames:shot.frames,hash:await mediaHash(blob),size:blob.size});chunks.push(blob);
  }
  const json=new TextEncoder().encode(JSON.stringify({version:1,project:p,records,shots,movie:boot.name}));
  if(json.length>16000000)throw Error('Project metadata exceeds 16 MB.');
  const header=new Uint8Array(8);header.set([79,82,66,49]);new DataView(header.buffer).setUint32(4,json.length,true);
  download(new Blob([header,json,...chunks],{type:'application/octet-stream'}),'orbit-project.orbit');
  notify('Project archive prepared with '+records.length+' sources. Keep the downloaded .orbit file.');
}
async function renderLocalCut(){
  if(busy||!project.film)return;
  if(project.clips.some(c=>c.liveShot||c.surfaces?.length))throw Error('Switch live shots back to original footage before regenerating the cast.');
  const version=JSON.stringify(project);
  pause();busy=true;document.body.classList.add('busy');
  notify('Rendering updated shots and rebuilding speech, effects and 3D layers…');
  try{
    const reply=await fetch('/retake',{method:'POST',headers:{'Content-Type':'application/json','X-Orbit-Request':'retake'},body:JSON.stringify(project.film)});
    if(!reply.ok)throw Error(await reply.text());
    await openLinked(await reply.blob(),version);
  }finally{busy=false;document.body.classList.remove('busy')}
}
async function openLinked(file,version){
  const len=new DataView(await file.slice(-4).arrayBuffer()).getUint32(0,true);
  if(!len||len>32*1024*1024||file.size<len+8)throw Error('Invalid reel directory.');
  const end=file.size-len-4;
  const {name,program,movieBytes,stemBytes,shots}=JSON.parse(await file.slice(end,-4).text());
  checkFilm(program.film);
  if(!Array.isArray(shots)||shots.length!==program.film.shots.length||shots.length>4096||
    !Number.isInteger(program.fps)||program.fps<1||program.fps>120||typeof name!=='string'||!name.toLowerCase().endsWith('.mp4'))
    throw Error('Invalid linked movie.');
  let cursor=4;
  const take=(n,type)=>{
    if(!Number.isSafeInteger(n)||n<=0||cursor+n>end)throw Error('Incomplete linked reel.');
    cursor+=n;return file.slice(cursor-n,cursor,type);
  };
  const bank=new Map(),movie=await loadAsset(name,take(movieBytes,'video/mp4'),'video',bank);
  shotRanges(program.shots,program.fps,movie.duration);
  const prefix=version?name+' · ':'';
  for(const stem of ['Dialogue.wav','Effects.wav']){
    const a=await loadAsset(prefix+stem,take(stemBytes,'audio/wav'),'sound',bank);
    a.stem=true;
  }
  for(const [i,s] of shots.entries()){
    if(s.id!==program.shots[i].id||s.size>128*1024*1024)throw Error('Mismatched 3D shot.');
    s.blob=take(s.size,'model/gltf-binary');
  }
  if(cursor!==end)throw Error('Reel size mismatch.');
  if(version){
    if(version!==JSON.stringify(project))throw Error('Your edit changed while rendering. The existing cut was kept.');
    const next=retarget(project,{...program,stemPrefix:prefix},movie);
    if([...bank.keys()].some(n=>library.has(n)))throw Error('The new take conflicts with existing media.');
    remember();project=next;pos=Math.min(pos,total());
    movie.generated=true;
    for(const [key,a] of bank)library.set(key,a);
    Object.assign(boot,{film:clone(next.film),name,fps:program.fps,layers:{shots}});
    refresh();thumbnails(movie).catch(fail);
    notify('Updated shots loaded with dialogue and effects. Undo restores the previous take.');return;
  }
  resetLibrary(bank);
  Object.assign(boot,{film:program.film,name,fps:program.fps,layers:{shots}});
  project={clips:[],format:'16:9',fps:program.fps};dirty=false;
  await openProgram({...program,name,layers:true},movie.blob);
}
function resetLibrary(replacement){
  stopMix();cuePlayers.clear();
  for(const a of library.values())if(a.url)URL.revokeObjectURL(a.url);
  library.clear();shots3D.clear();historyBack.length=historyNext.length=0;
  for(const [n,a] of replacement)library.set(n,a);
}
async function openArchive(file){
  const header=new DataView(await file.slice(0,8).arrayBuffer());
  if(header.byteLength===8&&header.getUint32(0)===0x4f464c31)return openLinked(file);
  if(header.byteLength!==8||header.getUint32(0)!==0x4f524231)throw Error('Invalid Orbit project header.');
  const len=header.getUint32(4,true);
  if(len>16000000||len+8>file.size)throw Error('Invalid project manifest length.');
  const doc=JSON.parse(await file.slice(8,8+len).text());
  if(doc.version!==1||!Array.isArray(doc.records)||!Array.isArray(doc.shots)||doc.records.length>20000||doc.shots.length>4096)
    throw Error('Unsupported archive manifest.');
  checkProject(doc.project);
  let cursor=8+len;
  const next=r=>{
    if(!Number.isSafeInteger(r.size)||r.size<=0||cursor+r.size>file.size)throw Error('Incomplete archive.');
    cursor+=r.size;return file.slice(cursor-r.size,cursor,r.type||'model/gltf-binary');
  };
  const replacement=new Map(),models=new Map();
  for(const r of doc.records){
    if(typeof r.name!=='string'||!r.name||replacement.has(r.name)||!['video','sound','photo','model'].includes(r.kind)||
       typeof r.type!=='string'||/svg|html|javascript/i.test(r.type))throw Error('Invalid media entry.');
    const blob=next(r);
    if(r.hash&&await mediaHash(blob)!==r.hash)throw Error('Damaged media in archive: '+r.name);
    const a=await loadAsset(r.name,blob,r.kind,replacement);
    if(r.stem)a.stem=true;if(r.take)a.take=blob;if(r.generated)a.generated=true;
  }
  for(const s of doc.shots){
    if(typeof s.id!=='string'||models.has(s.id))throw Error('Invalid mesh entry.');
    const blob=next(s);
    if(s.hash&&await mediaHash(blob)!==s.hash)throw Error('Damaged mesh in archive: '+s.id);
    const used=doc.project.clips.some(c=>c.liveShot===s.id);
    models.set(s.id,{id:s.id,first:s.first,frames:s.frames,blob,model:used?await Orbit3D.load(blob):null});
  }
  if(cursor!==file.size||usedMedia(doc.project).some(n=>!replacement.has(n))||
     doc.project.clips.some(c=>c.liveShot&&!models.has(c.liveShot)))throw Error('Project and archive assets differ.');
  resetLibrary(replacement);
  boot.layers={shots:[...models.values()].map(({id,first,frames,blob})=>({id,first,frames,blob}))};
  boot.name=doc.movie;boot.fps=doc.project.fps;boot.film=clone(doc.project.film??null);
  for(const [id,m] of models)if(m.model)shots3D.set(boot.name+'|'+id,m.model);
  if(doc.project.clips.some(c=>c.stage))registerStage();
  historyBack.length=historyNext.length=0;project=doc.project;selected=pos=0;dirty=false;
  refresh();notify('Project restored with '+replacement.size+' media sources.');
  for(const a of library.values())if(!a.stem)thumbnails(a).catch(fail);
}
