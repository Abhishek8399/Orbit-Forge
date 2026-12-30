// node checks/quality.cjs path/to/Orbit-Studio.html [linked-reel.orbit]
// Run against a six-clip layered studio with the portrait and its WAV.
const {chromium}=require('playwright');
const {pathToFileURL}=require('node:url');
const path=require('node:path'),fs=require('node:fs');
const assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({channel:'msedge',headless:true});
 try{
  const page=await browser.newPage({viewport:{width:1366,height:768},acceptDownloads:true});
  page.setDefaultTimeout(30000);
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  const click=sel=>page.locator(sel).click(),nav=name=>page.getByRole('button',{name,exact:true}).click();
  const adjust=(sel,v)=>page.locator(sel).evaluate((node,value)=>{
    node.value=value;
    for(const name of ['input','change'])node.dispatchEvent(new Event(name,{bubbles:true}));
  },v);
  const loading=()=>page.getByText(/Portrait ready/).waitFor({timeout:90000});
  await page.goto(pathToFileURL(path.resolve(process.argv[2])).href,{timeout:90000});
  await loading();
  const save=async()=>{
    const dl=page.waitForEvent('download');await click('#save');
    return JSON.parse(fs.readFileSync(await (await dl).path(),'utf8'));
  };
  const load=async doc=>{
    await page.evaluate(()=>document.querySelector('#notice').textContent='');
    await page.locator('#files').setInputFiles({name:'cut.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(doc))});
    await page.waitForFunction(()=>/Edit loaded|Project loaded/.test(document.querySelector('#notice').textContent));
  };
  const original=await save();
  await page.waitForFunction(()=>document.querySelectorAll('#audioTrack canvas').length===6);
  assert.ok(await page.locator('#audioTrack button').last().isVisible());
  await adjust('#scrub',1.125);
  assert.ok(await page.evaluate(()=>Math.abs(library.get(chosen().name).el.currentTime-pos)<.002),'Stem playback must advance picture');
  await page.locator('#strip button').nth(5).click();
  const length=original.project.clips.reduce((t,c)=>t+c.out-c.in,0);
  await click('#sceneRoom');await click('#add');await click('#toggleKey');
  await adjust('#scrub',length+2);await adjust('input[name=x]',.8);
  await page.locator('.diamond').first().click();
  assert.equal(await page.locator('input[name=x]').inputValue(),'0');
  await adjust('input[name=y]',.25);
  const keys=(await save()).project.clips.at(-1).objects[0].keys;
  assert.deepEqual(keys.map(k=>[k.x,k.y]),[[0,.25],[.8,0]]);
  await click('#cutRoom');await page.locator('#strip button').nth(3).click();
  await page.locator('nav').getByText('Title',{exact:true}).click();
  await page.locator('textarea[name=caption]').fill('Flight');
  const box=async sel=>page.locator(sel).nth(3).boundingBox();
  assert.ok(Math.abs((await box('#titles button')).x-(await box('#strip button')).x)<1);
  await click('#mixRoom');
  const wav=page.locator('#items button').filter({hasText:'hindi.wav'}).first();
  await wav.click();await wav.click();
  const rows=await page.locator('.cue.sound').evaluateAll(ns=>ns.map(n=>n.getBoundingClientRect().y));
  assert.equal(new Set(rows).size,2);
  await click('#cutRoom');await load(original);
  const missing=structuredClone(original);missing.project.clips[1].name='lost.mp4';
  await load(missing);await click('#export');
  assert.equal(await page.getByText(/^Record (MP4|WEBM)$/).isDisabled(),true);
  await click('#close');await load(original);
  await page.locator('#strip button').nth(5).click();await page.locator('nav').getByText('Picture',{exact:true}).click();
  await adjust('input[name=motion]',60);
  const pause=original.project.clips.slice(0,5).reduce((t,c)=>t+c.out-c.in,0)+1;
  await adjust('#scrub',pause);
  const scale=()=>page.evaluate(()=>{const {clip:c,local}=locate(pos);return c.zoom+c.motion*(c.in+local-(c.fxStart??c.in))/((c.fxEnd??c.out)-(c.fxStart??c.in))});
  const at=await scale();await click('#split');assert.ok(Math.abs(at-await scale())<.02);
  await click('#undo');
  const fitted=await page.evaluate(()=>{
    const before=clone(project);
    const info={fps:before.fps,shots:before.clips.filter(c=>c.shot).map(c=>({id:c.shot,seconds:c.shotEnd-c.shotStart}))};
    const c=before.clips[1],mid=c.in+.25;
    before.clips.splice(2,0,{...c,id:'right',in:mid,caption:'Keep me'});c.out=mid;before.format='1:1';
    const after=retarget(before,info,{name:'Take test.mp4',duration:info.shots.reduce((n,s)=>n+s.seconds,0)});
    return [after.clips.length,after.clips[2].caption,after.format,after.clips[2].in,after.clips.at(-1).name];
  });
  assert.deepEqual(fitted,[7,'Keep me','1:1',2.75,'portrait.glb']);
  const dl=page.waitForEvent('download',{timeout:60000});await click('#collect');const archive=await dl;
  assert.ok(fs.statSync(await archive.path()).size>60000000);
  const tmp=path.join(path.dirname(await archive.path()),'cold.orbit');await archive.saveAs(tmp);
  page.once('dialog',d=>d.accept());
  await page.locator('#files').setInputFiles(tmp);await page.getByText(/Project restored/).waitFor({timeout:90000});
  assert.deepEqual(await page.evaluate(()=>deliveryErrors()),[]);
  assert.equal(await page.evaluate(()=>!!canEditShot(chosen())),true);
  await click('#sceneRoom');await nav('Edit this shot in 3D');
  await page.getByText(/Live 3D enabled/).waitFor();
  const first=await page.locator('#rig option').nth(1).getAttribute('value');
  await page.locator('#rig').selectOption(first);await click('#toggleKey');await click('#forward');
  await adjust('input[name=ry]',18);
  assert.deepEqual(await page.evaluate(()=>chosen().poses[0].keys.map(k=>k.ry)),[0,18]);
  await nav('Clear joint motion');await click('#undo');await click('#cutRoom');
  page.once('dialog',d=>d.accept());
  if(process.argv[3]){
    await page.locator('#files').setInputFiles(path.resolve(process.argv[3]));
    await page.getByText(/Loaded 200 shots/).waitFor({timeout:90000});
    assert.equal(await page.locator('#strip button').count(),200);
    await adjust('#zoom',50);await adjust('#scrub',597.5);
    await click('#sceneRoom');await nav('Edit this shot in 3D');
    await page.getByText(/Live 3D enabled/).waitFor();
    assert.equal(await page.locator('#length').innerText(),'10:00.00');
    await page.waitForFunction(()=>document.querySelectorAll('#audioTrack canvas').length>0);
    assert.ok((await page.locator('#audioTrack canvas').count())<100);
  }
  assert.deepEqual(errors,[]);console.log('Passed keyed edits, title geometry, overlapping cues, missing-source blocking, split, shot relink, archive and requested long-film checks.');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
