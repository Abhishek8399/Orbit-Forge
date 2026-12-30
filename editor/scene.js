// Each edit is stored as ordinary project data. GPU objects never enter undo history.
let workspace='Edit',targetId='camera',scenePage='Transform',blankStage;
const shapes=['Box','Sphere','Cylinder','Cone','Ring','Knot','Crystal'];
const shots3D=new Map();
const cameraKeys=['yaw','pitch','dolly','lift','lightAngle','keyPower','exposure','emotionWeight','zoom','x','y','rotate','opacity'];
const objectKeys=['x','y','z','rx','ry','rz','sx','sy','sz','metal','rough','glow','twist','taper','bevel'];
const props=(obj,names)=>Object.fromEntries(names.map(k=>[k,obj[k]]));
const nowIn=c=>clamp(Math.round((c.in+pos-offset(selected))*project.fps)/project.fps,c.in,c.out);
function sampleKeys(base,t,names){
  const keys=base.keys;
  if(!keys?.length)return base;
  let b=keys.findIndex(k=>k.time>=t);
  if(b<0)b=keys.length-1;
  const l=keys[Math.max(0,b-1)],r=keys[b];
  let u=l===r?0:clamp((t-l.time)/(r.time-l.time),0,1);
  if(base.ease==='Hold')u=u>=1?1:0;
  else if(base.ease!=='Linear')u=u*u*(3-2*u);
  const result={...base};
  for(const name of names)result[name]=l[name]+(r[name]-l[name])*u;
  return result;
}
function poseAt(c,t){
  const p=sampleKeys(c,t,cameraKeys);
  if(!c.objects?.length&&!c.poses?.length)return p;
  const sampled=items=>items?.map(o=>sampleKeys(o,t,objectKeys));
  return {...p,objects:sampled(c.objects),poses:sampled(c.poses)};
}
function liveModel(c){
  if(c.stage)return blankStage??=Orbit3D.stage();
  return c.liveShot?shots3D.get(c.name+'|'+c.liveShot):library.get(c.name)?.model;
}
function canEditShot(c){
  if(!c||!boot.layers||project.needsRender||c.name!==boot.name||project.fps!==boot.fps||
     JSON.stringify(project.film)!==JSON.stringify(boot.film))return null;
  return boot.layers.shots.find(s=>s.id===c.shot&&Math.round(c.in*project.fps)>=s.first&&Math.round(c.out*project.fps)<=s.first+s.frames);
}
async function getShot(id){
  const key=boot.name+'|'+id;
  if(shots3D.has(key))return shots3D.get(key);
  const shot=boot.layers?.shots.find(s=>s.id===id);
  if(!shot)throw Error('Reopen this edit with its original layered film.');
  const model=await Orbit3D.load(shot.blob||new Blob([bytes64(shot.model)],{type:'model/gltf-binary'}));
  shots3D.set(key,model);return model;
}
async function prepareScenes(p){
  for(const c of p.clips){
    if(c.liveShot)await getShot(c.liveShot);
    if(c.stage)registerStage();
  }
}
function initializeSpaces(){
  document.body.dataset.space=workspace;
  for(const [id,name] of [['cutRoom','Edit'],['sceneRoom','Scene'],['mixRoom','Mixer']])
    $(id).setAttribute('aria-pressed',String(workspace===name));
  $('libraryTitle').textContent=workspace==='Scene'?'Scene tree':'Media';
  $('viewLabel').textContent=workspace==='Scene'?'3D viewport':workspace==='Mixer'?'Mix monitor':'Program';
  $('generate').hidden=workspace!=='Edit';
  $('add').textContent=workspace==='Scene'?'+ New scene':'+ Import';
}
function changeSpace(name){
  if(busy)return;
  pause();workspace=name;targetId='camera';
  if(name==='Edit'&&!controls[tab]&&!['Activity','Acting'].includes(tab))tab='Picture';
  refresh();
  if(compact.matches)panels(name==='Scene',name==='Mixer');
}
on('sceneRoom',()=>changeSpace('Scene'));on('mixRoom',()=>changeSpace('Mixer'));on('cutRoom',()=>changeSpace('Edit'));
function makeObject(shape){
  return {shape,id:'part-'+crypto.randomUUID(),x:0,y:0,z:0,rx:0,ry:0,rz:0,sx:.65,sy:.65,sz:.65,
    color:'#e7ad55',rough:.29,metal:.6,glow:0,bevel:.09,taper:0,twist:0,wire:false,hidden:false};
}
function registerStage(){
  if(!library.has('Orbit scene'))library.set('Orbit scene',{name:'Orbit scene',kind:'model',model:blankStage??=Orbit3D.stage(),duration:6,thumbs:new Map(),el:{}});
}
function newScene(){
  if(busy)return;
  try{registerStage()}catch(e){fail(e);return}
  pause();remember();workspace='Scene';
  const c=blank('Orbit scene','Studio '+(project.clips.filter(s=>s.stage).length+1),0,6);
  const knot=Object.assign(makeObject('Knot'),{color:'#efb85c',metal:.86,rough:.24,sx:1.25,sy:1.25,sz:1.25,rx:22,rz:-15});
  const plinth=Object.assign(makeObject('Cylinder'),{y:-.7,sx:1.36,sy:.16,sz:1.36,color:'#317580',metal:.81});
  const ring=Object.assign(makeObject('Ring'),{y:-.60,rx:90,sx:1.42,sy:1.42,sz:.24,glow:.62,color:'#65dfdb'});
  Object.assign(c,{stage:true,objects:[knot,plinth,ring],pitch:10,background:'#152334',turn:18,shadow:true});
  project.clips.push(c);selected=project.clips.length-1;pos=offset(selected);targetId=knot.id;
  scenePage='Transform';refresh();thumbnails(library.get(c.name)).catch(fail);notify('New 3D scene. Drag a part to move it or select the camera to orbit.');
}
function meshIndex(){return targetId.startsWith('mesh-')?Number(targetId.slice(5)):-1}
function activeObject(c){return c?.objects?.find(o=>o.id===targetId)||c?.poses?.find(o=>o.id===targetId)}
function poseNode(c,joint){
  const node=liveModel(c)?.rig[joint];
  if(!node)throw Error('Select an available joint.');
  const id='joint-'+joint;
  if(!c.poses?.some(o=>o.id===id)){
    remember();
    (c.poses??=[]).push({...makeObject('Box'),id,joint,nodeName:node.name,sx:1,sy:1,sz:1});
  }
  selectTarget(id);
}
function selectTarget(id){
  if(compact.matches)panels(false,true);
  targetId=id;scenePage=meshIndex()>=0?'Material':'Transform';mediaList();inspector();keyTrack();paint();
}
function sceneTree(root){
  const c=chosen(),model=c&&liveModel(c);
  $('info').textContent='Drag on the preview to move a part. Drag with Shift to orbit.';
  if(!c||!model){
    root.append(el('p','Choose a 3D shot on the timeline or start a scene.','hint'),
      button('Import GLB',()=>$('files').click()));return;
  }
  function row(id,name,kind){
    const b=button('',()=>selectTarget(id),'treeNode');
    b.classList.toggle('selected',id===targetId);
    b.append(el('span',kind),el('strong',name));b.title=name;root.append(b);
  }
  row('camera','Camera & lights','◉');
  for(const [index,o] of (c.objects||[]).entries())row(o.id,o.shape+' '+(index+1),o.hidden?'–':'◇');
  if(model.rig.length){
    const list=el('select');list.ariaLabel='Pose a joint';list.id='rig';
    list.append(new Option('Pose a joint or object…',''));
    const ordered=model.rig.map((node,i)=>({...node,i})).sort((a,b)=>Number(b.bone)-Number(a.bone));
    for(const {name,i,bone} of ordered)list.append(new Option((bone?'Bone · ':'')+(name||'Joint')+'  #'+(i+1),i));
    list.value=String(activeObject(c)?.joint??'');
    list.onchange=()=>{if(list.value!=='')poseNode(c,Number(list.value));else selectTarget('camera')};
    root.append(list);
  }
  if(model.meshes.length){
    const search=el('input');search.placeholder='Find a mesh';search.type='search';search.ariaLabel='Find a mesh';root.append(search);
    const list=el('div',undefined,'meshTree');root.append(list);
    function results(){
      list.replaceChildren();const query=search.value.toLowerCase();
      let shown=0;
      model.meshes.forEach((mesh,i)=>{
        if(!mesh.name.toLowerCase().includes(query)||shown++>=100)return;
        const id='mesh-'+i,b=button(mesh.name,()=>selectTarget(id),'meshNode');
        b.classList.toggle('selected',id===targetId);b.title=mesh.name;list.append(b);
      });
      if(shown>100)list.append(el('small','Showing 100 of '+shown+'. Refine the search.'));
    }
    search.oninput=results;results();
  }
}
function recordKey(target,names,time,changed=[]){
  const list=target.keys??=[];
  const existing=list.findIndex(k=>Math.abs(k.time-time)<.5/project.fps);
  const key={time,...props(sampleKeys(target,time,names),names)};
  for(const channel of changed)key[channel]=target[channel];
  if(existing>=0)list[existing]=key;else list.push(key);
  list.sort((a,b)=>a.time-b.time);
}
function keyTrack(){
  const root=$('keys');root.replaceChildren();
  if(workspace!=='Scene')return;
  const c=chosen();if(!c)return;
  const target=activeObject(c)||c;
  for(const key of target.keys||[]){
    if(key.time<c.in||key.time>c.out)continue;
    const t=offset(selected)+key.time-c.in;
    const b=button('◆',()=>{pause();seek(Math.min(t,offset(selected)+duration(c)-.00001),false);inspector()},'diamond');
    b.style.left=100*t/total()+'%';b.title='Key at '+fmt(t);b.ariaLabel=b.title;root.append(b);
  }
}
function addShape(c,shape){
  if(c.objects?.length>=128)throw Error('This shot already contains 128 added parts.');
  remember();const o=makeObject(shape);
  if(liveModel(c)?.portrait){o.x=.52;o.z=.45}
  (c.objects??=[]).push(o);selectTarget(o.id);notify('Added '+o.shape);
}
function sceneControls(root,tabs,c){
  if(!c){root.append(button('Create 3D scene',newScene,'primary'));return}
  const model=liveModel(c);
  if(!model){
    const shot=canEditShot(c);
    if(shot){
      const activate=button('Edit this shot in 3D',async()=>{
        activate.disabled=true;notify('Preparing '+c.title+' geometry…');
        try{
          const m=await getShot(shot.id);
          if(chosen()!==c||workspace!=='Scene')return;
          remember();c.liveShot=shot.id;c.liveFirst=shot.first/project.fps;c.animation=m.names[0]||'';
          targetId='camera';refresh();notify('Live 3D enabled. Camera and lighting now update in the viewport.');
        }catch(e){activate.disabled=false;fail(e)}
      },'primary');
      root.append(activate,el('p','Keep the original sound. The live renderer uses editable lighting, so the colors can change.'));
    }else root.append(el('p','This clip is flat media. Select a model, add a scene or use a film built with -layers.'));
    root.append(button('New 3D scene',newScene),button('Back to edit',()=>changeSpace('Edit')));return;
  }
  let obj=activeObject(c);
  if(!obj&&meshIndex()<0)targetId='camera';
  const mi=meshIndex(),mesh=model.meshes[mi];
  if(!mesh&&!obj)targetId='camera';
  const target=obj||c,names=obj?objectKeys:cameraKeys;
  const posing=Number.isInteger(obj?.joint);
  if(posing)root.append(el('h3','Pose · '+(obj.nodeName||'Joint')),el('p','Local offsets follow the source animation. Add keys to animate this joint.'));
  const pages=posing?['Transform']:mesh?['Material']:obj?['Transform','Material','Shape']:['Transform','Light','Acting'];
  if(!pages.includes(scenePage))scenePage=pages[0];
  for(const label of pages){
    const b=button(label,()=>{scenePage=label;inspector()},'');b.setAttribute('aria-pressed',String(scenePage===label));tabs.append(b);
  }
  const toolbar=el('div',undefined,'partBar'),shape=el('select');shape.ariaLabel='Primitive';
  for(const k of shapes)shape.append(new Option(k,k));
  toolbar.append(shape,button('+ Add',()=>{
    try{addShape(c,shape.value)}catch(e){fail(e)}
  },'sub'));root.append(toolbar);
  if(mesh){
    const edit=c.surfaces?.find(s=>s.i===mi)||{...mesh,i:mi,hidden:false};
    const apply=()=>{const list=c.surfaces??=[];if(!list.includes(edit))list.push(edit);paint()};
    root.append(el('h3',mesh.name));
    for(const [key,desc] of Object.entries({color:['Tint','color'],rough:['Roughness',0,1,.01,''],metal:['Metallic',0,1,.01,'']}))field(root,edit,key,desc,apply);
    root.append(button(edit.hidden?'Show mesh':'Hide mesh',()=>{remember();edit.hidden=!edit.hidden;apply();inspector()}),
      button('Restore material',()=>{remember();c.surfaces=(c.surfaces||[]).filter(s=>s.i!==mi);paint();inspector()}));
    return;
  }
  const keys=el('div',undefined,'partBar');
  const toggle=()=>{
    pause();remember();
    const time=nowIn(c),at=target.keys?.findIndex(k=>Math.abs(k.time-time)<.5/project.fps)??-1;
    if(at>=0)target.keys.splice(at,1);else recordKey(target,names,time);
    keyTrack();inspector();paint();notify(at>=0?'Keyframe removed':'Keyframe added. Move the playhead and adjust a control for the next key.');
  };
  const keyButton=button('◆ Keyframe',toggle,'keyButton');
  function keyName(){keyButton.textContent=target.keys?.some(k=>Math.abs(k.time-nowIn(c))<.5/project.fps)?'◆ Remove key':'◇ Add key'}
  keyName();keyButton.id='toggleKey';keyButton.updateLabel=keyName;
  keys.append(keyButton,el('small',(target.keys?.length||0)+' keys'));root.append(keys);
  if(target.keys?.length){target.ease??='Smooth';field(root,target,'ease',['Interpolation',['Smooth','Linear','Hold']],paint)}
  const material={color:['Color','color'],rough:['Roughness',0,1,.01,''],metal:['Metallic',0,1,.01,''],glow:['Emission',0,2,.02,'']};
  const shapeFields={twist:['Twist',-360,360,1,'°'],taper:['Taper',-1.8,1.8,.01,'']};
  if(obj?.shape==='Box')shapeFields.bevel=['Corner radius',0,.49,.01,''];
  const transforms={};
  for(const [prefix,label,min,max,step] of [['','Move',-2,2,.01],['r','Rotate',-360,360,1],['s','Scale',.01,3,.01]])
    for(const axis of ['x','y','z'])transforms[prefix+axis]=[label+' '+axis.toUpperCase(),min,max,step,prefix==='r'?'°':''];
  const cameraFields={Transform:['yaw','pitch','dolly','lift','turn','tempo'],Light:['lightAngle','keyPower','exposure'],Acting:['expression','emotionWeight']};
  const fields=obj?({Transform:transforms,Material:material,Shape:shapeFields})[scenePage]:
    Object.fromEntries(cameraFields[scenePage].map(k=>[k,controls['3D'][k]]));
  if(!obj&&scenePage==='Light')fields.background=['Backdrop','color'];
  if(!obj&&scenePage==='Acting'&&model.names.length)fields.animation=['Motion',['',...model.names]];
  for(const [k,desc] of Object.entries(fields)){
    field(root,target,k,desc,()=>{
      if(target.keys?.length&&names.includes(k)){recordKey(target,names,nowIn(c),[k]);keyTrack();keyName()}
      paint();
    });
  }
  if(posing){
    root.append(button('Clear joint motion',()=>{remember();c.poses=c.poses.filter(p=>p!==obj);selectTarget('camera')}));
  }else if(obj){
    root.append(button(obj.wire?'Solid view':'Wireframe',()=>{remember();obj.wire=!obj.wire;paint();inspector()}),
      button('Duplicate part',()=>{if(c.objects.length>=128)return;remember();const o=clone(obj);o.id=makeObject(o.shape).id;o.x+=.15;for(const k of o.keys||[])k.x+=.15;c.objects.push(o);selectTarget(o.id)}),
      button('Remove part',()=>{remember();c.objects=c.objects.filter(o=>o!==obj);selectTarget('camera')}));
  }else if(c.liveShot)root.append(button('Use original footage',()=>{remember();delete c.liveShot;delete c.liveFirst;refresh()}));
}
let viewportDrag;
canvas.addEventListener('pointerdown',e=>{
  if(workspace!=='Scene'||busy||!chosen()||e.button!==0)return;
  const c=chosen(),m=liveModel(c);if(!m)return;
  pause();const b=canvas.getBoundingClientRect(),s=(c.zoom+c.motion*(pos-offset(selected))/duration(c))/100;
  const side=s*(m.portrait?b.height:(c.fit==='Fill'?Math.max(b.width,b.height):Math.min(b.width,b.height)));
  const x=e.clientX-b.left-b.width*(.5+c.x/100),y=e.clientY-b.top-b.height*(.5+c.y/100);
  const rad=-c.rotate*Math.PI/180,ar=c.liveShot?(boot.film.width/boot.film.height):1;
  const id=e.shiftKey?'camera':m.pick(2*(x*Math.cos(rad)-y*Math.sin(rad))/(side*ar),-2*(x*Math.sin(rad)+y*Math.cos(rad))/side);
  selectTarget(id);
  const obj=activeObject(c);
  viewportDrag={x:e.clientX,y:e.clientY,start:sampleKeys(obj||c,nowIn(c),obj?objectKeys:cameraKeys),c,obj,side,changed:false};
  canvas.setPointerCapture(e.pointerId);
});
canvas.addEventListener('pointermove',e=>{
  const d=viewportDrag;if(!d)return;
  const dx=e.clientX-d.x,dy=e.clientY-d.y;
  if(!d.changed&&Math.abs(dx)+Math.abs(dy)<3)return;
  if(!d.changed){remember();d.changed=true}
  const {obj,c,start}=d;
  if(obj){obj.x=clamp(start.x+dx*2.3/d.side,-2,2);obj.y=clamp(start.y-dy*2.3/d.side,-2,2)}
  else{c.yaw=clamp(start.yaw+dx*.45,-180,180);c.pitch=clamp(start.pitch+dy*.45,-89,89)}
  if((obj||c).keys?.length)recordKey(obj||c,obj?objectKeys:cameraKeys,nowIn(c),obj?['x','y']:['yaw','pitch']);
  paint();
});
canvas.addEventListener('lostpointercapture',()=>{viewportDrag=null;inspector();keyTrack()});
function checkSceneData(c){
  if(c.objects!==undefined&&(!Array.isArray(c.objects)||c.objects.length>128))throw Error('Invalid 3D objects.');
  if(c.surfaces!==undefined&&(!Array.isArray(c.surfaces)||c.surfaces.length>16000||c.surfaces.some(s=>!Number.isInteger(s.i)||s.i<0||!/^#[\da-f]{6}$/i.test(s.color)||![s.rough,s.metal].every(v=>Number.isFinite(v)&&v>=0&&v<=1))))throw Error('Invalid material.');
  if(c.liveShot&&(!Number.isFinite(c.liveFirst)||c.liveFirst<0||typeof c.liveShot!=='string'))throw Error('Invalid shot timing.');
  if(c.poses!==undefined&&(!Array.isArray(c.poses)||c.poses.length>16000||new Set(c.poses.map(p=>p.joint)).size!==c.poses.length||
    c.poses.some(p=>!Number.isInteger(p.joint)||p.joint<0||p.id!=='joint-'+p.joint||typeof p.nodeName!=='string')))throw Error('Invalid rig controls.');
  for(const target of [c,...c.objects||[],...c.poses||[]]){
    const names=target===c?cameraKeys:objectKeys;
    if(target!==c&&(!shapes.includes(target.shape)||typeof target.id!=='string'||!/^#[\da-f]{6}$/i.test(target.color)||names.some(k=>!Number.isFinite(target[k])||Math.abs(target[k])>1000)))throw Error('Invalid mesh data.');
    if(target.keys!==undefined&&(!Array.isArray(target.keys)||target.keys.length>20000||target.keys.some((key,i)=>!Number.isFinite(key.time)||key.time<0||(i&&key.time<=target.keys[i-1].time)||names.some(k=>!Number.isFinite(key[k])||Math.abs(key[k])>1000))))throw Error('Invalid keyframes.');
  }
}
