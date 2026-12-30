// Build once into the offline editor. No runtime CDN, network or external URIs.
import * as THREE from 'three';
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js';
import { RoomEnvironment } from 'three/addons/environments/RoomEnvironment.js';
import { MeshoptDecoder } from 'three/addons/libs/meshopt_decoder.module.js';
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js';

let renderer, environment;
function device(){
  if(renderer)return renderer;
  renderer=new THREE.WebGLRenderer({alpha:true,antialias:true,preserveDrawingBuffer:true});
  renderer.setPixelRatio(1);
  renderer.toneMapping=THREE.ACESFilmicToneMapping;
  renderer.shadowMap.enabled=true;
  renderer.shadowMap.type=THREE.PCFSoftShadowMap;
  const prefilter=new THREE.PMREMGenerator(renderer),room=new RoomEnvironment();
  environment=prefilter.fromScene(room,.032).texture;
  prefilter.dispose();room.dispose();
  return renderer;
}
function verify(bytes){
  if(bytes.byteLength<28||bytes.byteLength>128*1024*1024)throw Error('Use a self-contained GLB under 128 MiB.');
  const view=new DataView(bytes),u=i=>view.getUint32(i,true),len=u(12);
  if(u(0)!==0x46546c67||u(4)!==2||u(8)!==bytes.byteLength||u(16)!==0x4e4f534a||len>bytes.byteLength-20)throw Error('Expected a glTF 2.0 binary model.');
  const json=JSON.parse(new TextDecoder().decode(new Uint8Array(bytes,20,len)));
  if([...json.images||[],...json.buffers||[]].some(r=>r.uri!==undefined))throw Error('External model resources are disabled. Embed the images and buffers in the GLB.');
  if(json.extensionsUsed?.some(ext=>['KHR_draco_mesh_compression','KHR_texture_basisu'].includes(ext)))throw Error('Export the GLB with uncompressed geometry and PNG or JPEG images.');
  if((json.nodes?.length||0)>16000||(json.accessors||[]).reduce((n,a)=>n+a.count,0)>45000000)throw Error('Use a smaller model or reduce the animation sample rate.');
}
const normalize=name=>name.replace(/[^a-z0-9]/ig,'').toLowerCase();
const expressions={
  Smile:[/mouthsmile|smileleft|smileright|^smile$|happy|joy/,.8],
  Sad:[/mouthfrown|sad|browinnerup/,.58],
  Surprised:[/browouterup|eyewide|surprise|jawopen|eyebrowsraised|eyesopenedmax/,.63],
  Angry:[/browdown|angry|nosesneer/,.7],
};
export async function load(file){
  const bytes=await file.arrayBuffer();verify(bytes);
  const manager=new THREE.LoadingManager();
  manager.setURLModifier(url=>{if(!url.startsWith('blob:'))throw Error('Only embedded model data is allowed.');return url});
  const asset=await new GLTFLoader(manager).setMeshoptDecoder(MeshoptDecoder).parseAsync(bytes,'');
  return buildScene(asset);
}
export function stage(){
  return buildScene({scene:new THREE.Group(),animations:[],blank:true});
}
function buildScene(asset){
  const r=device(),scene=new THREE.Scene(),camera=new THREE.PerspectiveCamera(32,1,.01,200);
  camera.position.set(0,0,4.1);camera.lookAt(0,0,0);
  scene.environment=environment;scene.environmentIntensity=.68;
  const pivot=new THREE.Group(),model=asset.scene;
  const bounds=new THREE.Box3().setFromObject(model,true);
  const size=bounds.getSize(new THREE.Vector3()),center=bounds.getCenter(new THREE.Vector3());
  const denom=asset.blank?1:Math.max(size.x,size.y,size.z);
  if(!Number.isFinite(denom)||denom<1e-8)throw Error('The model has no visible geometry.');
  const sc=1.93/denom;
  const mount=new THREE.Group();mount.scale.setScalar(sc);mount.position.copy(center).multiplyScalar(-sc);
  mount.add(model);pivot.add(mount);scene.add(pivot);
  const key=new THREE.DirectionalLight(0xffefd9,3.3);key.position.set(3.2,4,4);
  key.castShadow=true;key.shadow.mapSize.set(1536,1536);
  Object.assign(key.shadow.camera,{left:-1.8,right:1.8,bottom:-1.8,top:1.8,near:.1,far:14});
  key.shadow.camera.updateProjectionMatrix();key.shadow.bias=-.0003;key.shadow.normalBias=.007;
  const rim=new THREE.DirectionalLight(0xaddbff,2.2);rim.position.set(-3,2,-3);
  const fill=new THREE.HemisphereLight(0xe5efff,0xffd6b4,.88);scene.add(key,rim,fill);
  const floor=new THREE.Mesh(new THREE.PlaneGeometry(10,10),new THREE.ShadowMaterial({opacity:.34}));
  floor.rotation.x=-Math.PI/2;floor.position.y=-size.y*sc/2-.002;floor.receiveShadow=true;scene.add(floor);
  const morphs=[],rig=[],restore=[];let bones=0,triangles=0,portrait=false;
  model.traverse(o=>{
    if(o.isBone)bones++;
    if(o.isBone||(o.name&&!o.isCamera&&o!==model))rig.push(o);
    if(!o.isMesh)return;
    o.castShadow=o.receiveShadow=true;
    const mat=o.material;
    if(mat?.name==='WovenIndigo'){
      mat.color.setRGB(.018,.082,.206);mat.roughness=.72;
      const p=o.geometry.attributes.position;
      for(let i=0;i<p.count;i++){
        const y=p.getY(i),flare=Math.exp(-Math.pow((y-1.454)/.024,2));
        p.setXYZ(i,p.getX(i)*(1+.15*flare),y+.031*flare,p.getZ(i)*(1+.2*flare));
      }
      p.needsUpdate=true;o.geometry.computeVertexNormals();
    }
    if(mat?.name==='VitMouth'){mat.color.setRGB(.38,.27,.28);mat.roughness=.74}
    if(mat?.name==='VitSkin'){
      portrait=true;mat.roughnessMap=null;mat.roughness=.68;mat.normalScale.set(.17,.17);
      mat.color.setRGB(1,.96,.95);mat.metalness=0;
      // Filter tiny skin texture details before downsampling to the delivery grid.
      mat.onBeforeCompile=shader=>{
        const filtered=THREE.ShaderChunk.map_fragment.replace(/texture2D\(\s*map,\s*vMapUv\s*\)/,'texture2D(map, vMapUv, 1.6)');
        shader.fragmentShader=shader.fragmentShader.replace('#include <map_fragment>',filtered);
      };
      mat.needsUpdate=true;
    }
    // The source portrait expects a custom cornea shader. Project its iris
    // cap onto the exposed sclera for the standard PBR material used here.
    if(/^VitIris/.test(mat?.name)){
      const p=o.geometry.attributes.position;
      for(let i=0;i<p.count;i++){
        const x=p.getX(i)*.85,y=p.getY(i)*.85;
        p.setXYZ(i,x,y,Math.sqrt(Math.max(0,.01572**2-x*x-y*y)));
      }
      p.needsUpdate=true;o.geometry.computeVertexNormals();o.geometry.computeBoundingSphere();
      o.castShadow=false;mat.roughness=.22;mat.color.setRGB(.72,.76,.8);
      const pupil=new THREE.Mesh(new THREE.CircleGeometry(.00252,32),new THREE.MeshBasicMaterial({color:0x171214}));
      pupil.position.z=.01582;o.add(pupil);
      const spot=new THREE.Mesh(new THREE.SphereGeometry(.00054,12,8),new THREE.MeshBasicMaterial({color:0xfff4e5}));
      spot.position.set(.00148,.00168,.01594);o.add(spot);
    }
    if(/^VitSclera/.test(mat?.name)){mat.color.setRGB(.76,.75,.72);mat.roughness=.37}
    if(mat?.name==='VitBrowCardsMat'){o.scale.y=.44;o.position.y=1.65*(1-.44)-.001}
    if(mat?.userData?.orbitHair&&mat.aoMap){
      mat.alphaMap=mat.aoMap;mat.aoMap=null;mat.alphaTest=.025;mat.alphaToCoverage=false;mat.roughness=.73;
      mat.transparent=true;mat.depthWrite=false;mat.opacity=mat.name==='VitBrowCardsMat'?.5:.87;
      mat.color.setRGB(.52,.31,.19);
      mat.needsUpdate=true;
    }
    if(mat?.transparent)o.castShadow=false;
    triangles+=(o.geometry.index?.count||o.geometry.attributes.position.count)/3;
    for(const [k,i] of Object.entries(o.morphTargetDictionary||{}))morphs.push({o,i,key:normalize(k),base:o.morphTargetInfluences[i]});
  });
  const mixer=new THREE.AnimationMixer(model),actions=asset.animations.map(a=>mixer.clipAction(a));
  const originals=[],extras=new Map(),ray=new THREE.Raycaster(),shotLens=new THREE.PerspectiveCamera();
  let eye=camera;
  model.traverse(o=>{
    if(o.isMesh){
      o.userData.orbitIndex=originals.length;
      originals.push({o,mat:o.material,name:o.name||o.material?.name||'Mesh '+(originals.length+1),show:o.visible});
    }
  });
  const changed=new Set();
  function arrange(c){
    for(const i of changed){
      const rec=originals[i];
      rec.o.visible=rec.show;rec.o.material=rec.mat;
    }
    changed.clear();
    for(const edit of c.surfaces||[]){
      const rec=originals[edit.i];
      if(!rec)continue;
      changed.add(edit.i);rec.o.visible=!edit.hidden;
      if(edit.color&&rec.mat?.isMeshStandardMaterial){
        rec.tint??=rec.mat.clone();rec.tint.color.set(edit.color);
        rec.tint.metalness=edit.metal;rec.tint.roughness=edit.rough;rec.o.material=rec.tint;
      }
    }
    const items=c.objects||[];
    for(const [id,m] of extras)if(!items.some(x=>x.id===id)){
      pivot.remove(m);m.material.dispose();m.geometry.dispose();extras.delete(id);
    }
    for(const item of items){
      let m=extras.get(item.id);
      const shape=[item.shape,item.taper,item.twist,item.bevel].join('/');
      if(!m){
        m=new THREE.Mesh(undefined,new THREE.MeshStandardMaterial());
        m.castShadow=m.receiveShadow=true;m.userData.objectID=item.id;
        pivot.add(m);extras.set(item.id,m);
      }
      if(m.userData.shape!==shape){
        m.geometry.dispose();m.geometry=geometry(item);m.userData.shape=shape;
      }
      m.visible=!item.hidden;
      m.position.set(item.x,item.y,item.z);
      m.scale.set(item.sx,item.sy,item.sz);
      m.rotation.set(item.rx*Math.PI/180,item.ry*Math.PI/180,item.rz*Math.PI/180);
      m.material.color.set(item.color);m.material.roughness=item.rough;m.material.metalness=item.metal;
      m.material.wireframe=item.wire;m.material.emissive.set(item.color);m.material.emissiveIntensity=item.glow;
    }
  }
  function pick(x,y){
    ray.setFromCamera(new THREE.Vector2(x,y),eye);
    for(const hit of ray.intersectObject(pivot,true)){
      if(!hit.object.visible)continue;
      const d=hit.object.userData;
      if(d.objectID)return d.objectID;
      if(Number.isInteger(d.orbitIndex))return 'mesh-'+d.orbitIndex;
    }
    return 'camera';
  }
  const names=asset.animations.map((a,i)=>String(i+1)+' · '+(a.name||'Take'));
  let playing=-1;
  function draw(t,c,energy=0){
    while(restore.length){
      const {node,q,p,s}=restore.pop();
      node.quaternion.copy(q);node.position.copy(p);node.scale.copy(s);
    }
    arrange(c);
    for(const m of morphs)m.o.morphTargetInfluences[m.i]=m.base;
    const index=names.indexOf(c.animation);
    if(index!==playing){
      mixer.stopAllAction();playing=index;
      if(index>=0)actions[index].reset().play();
    }
    if(index>=0)mixer.setTime(t*c.tempo/100);
    // Offset the evaluated animation, restoring it before each subsequent sample.
    for(const key of c.poses||[]){
      const node=rig[key.joint];
      if(!node||node.name!==key.nodeName)throw Error('Rig changed. Relink the original model.');
      restore.push({node,q:node.quaternion.clone(),p:node.position.clone(),s:node.scale.clone()});
      const deg=Math.PI/180;
      node.quaternion.multiply(new THREE.Quaternion().setFromEuler(new THREE.Euler(key.rx*deg,key.ry*deg,key.rz*deg,'XYZ')));
      node.position.add(new THREE.Vector3(key.x,key.y,key.z));
      node.scale.multiply(new THREE.Vector3(key.sx,key.sy,key.sz));
    }
    const mood=expressions[c.expression];
    for(const m of morphs){
      let amount=0;
      if(mood&&mood[0].test(m.key))amount=mood[1]*c.emotionWeight/100;
      if(c.lips&&/jawopen|mouthopen|visemeaa|^aa02$/.test(m.key))amount=Math.max(amount,Math.min(.86,energy*2.3));
      if(c.lips&&m.key==='jawlower')amount=Math.max(amount,Math.min(.32,energy*.95));
      if(c.lips&&m.key==='mouthlargeopened')amount=Math.max(amount,Math.min(.13,energy*.45));
      if(c.lips&&m.key==='ow08')amount=Math.max(amount,Math.min(.28,energy*(.45+.38*Math.sin(t*14))));
      if(c.blink&&/eyeblink|blinkleft|blinkright|eyesclosedmax/.test(m.key))amount=Math.max(amount,Math.max(0,1-Math.abs((t+1.3)%3.7-1.85)/.092));
      if(amount)m.o.morphTargetInfluences[m.i]=Math.max(amount,m.o.morphTargetInfluences[m.i]);
    }
    const rad=Math.PI/180;
    pivot.rotation.set((c.pitch+(portrait?1.3*Math.sin(t*2.3):0))*rad,(c.yaw+c.turn*t+(portrait?3.2*Math.sin(t*1.45):0))*rad,0,'YXZ');
    pivot.position.y=c.lift/100;
    floor.position.y=(asset.blank?-.79:-size.y*sc/2-.002)+c.lift/100;
    floor.visible=c.shadow&&!portrait;
    key.position.set(Math.sin(c.lightAngle*rad)*5,4,Math.cos(c.lightAngle*rad)*5);
    key.intensity=c.keyPower/100*3.3;r.toneMappingExposure=c.exposure/100*(portrait?1.19:1.08);
    eye=camera;
    if(c.liveShot&&asset.cameras?.length){
      const source=asset.cameras[0];
      pivot.updateMatrixWorld(true);
      shotLens.position.copy(pivot.worldToLocal(source.getWorldPosition(new THREE.Vector3())));
      shotLens.quaternion.copy(pivot.getWorldQuaternion(new THREE.Quaternion()).invert()).multiply(source.getWorldQuaternion(new THREE.Quaternion()));
      shotLens.aspect=source.aspect;shotLens.fov=source.fov;shotLens.near=.0001;shotLens.far=1000;
      eye=shotLens;
    }
    const limit=Math.min(r.capabilities.maxTextureSize,4096);
    const goal=c.renderSize?Math.ceil(c.renderSize/Math.max(1,eye.aspect)):(c.resolution===2?1728:1152);
    const dim=Math.min(limit,Math.round(limit/Math.max(1,eye.aspect)),goal);
    const width=Math.min(limit,Math.round(dim*eye.aspect));
    if(r.domElement.width!==width||r.domElement.height!==dim)r.setSize(width,dim,false);
    eye.zoom=c.dolly/100;eye.updateProjectionMatrix();
    r.render(scene,eye);
    return r.domElement;
  }
  return {draw,names,bones,portrait,pick,rig:rig.map(o=>({name:o.name,bone:!!o.isBone})),meshes:originals.map(x=>({name:x.name,color:'#'+(x.mat?.color?.getHexString()||'ffffff'),metal:x.mat?.metalness??0,rough:x.mat?.roughness??.6})),triangles:Math.round(triangles),morphs:new Set(morphs.map(m=>m.key)).size,
    duration:Math.max(3,...asset.animations.map(a=>a.duration)),source:asset};
}

function geometry(o){
  let mesh;
  switch(o.shape){
    case 'Box':mesh=new RoundedBoxGeometry(1,1,1,6,o.bevel);break;
    case 'Sphere':mesh=new THREE.SphereGeometry(.5,48,32);break;
    case 'Cylinder':mesh=new THREE.CylinderGeometry(.5,.5,1,48,20);break;
    case 'Cone':mesh=new THREE.ConeGeometry(.5,1,48,20);break;
    case 'Ring':mesh=new THREE.TorusGeometry(.42,.065,16,72);break;
    case 'Knot':mesh=new THREE.TorusKnotGeometry(.34,.105,120,18);break;
    case 'Crystal':mesh=new THREE.IcosahedronGeometry(.55,0);break;
    default:throw Error('Unknown mesh type');
  }
  if(o.twist||o.taper){
    const p=mesh.attributes.position;
    for(let i=0;i<p.count;i++){
      const y=p.getY(i),k=Math.max(.04,1+y*o.taper),a=y*o.twist*Math.PI/180;
      const x=p.getX(i)*k,z=p.getZ(i)*k;
      p.setXYZ(i,Math.cos(a)*x-Math.sin(a)*z,y,Math.sin(a)*x+Math.cos(a)*z);
    }
    mesh.computeVertexNormals();
  }
  return mesh;
}
