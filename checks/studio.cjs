// Exercise the packaged local application in an isolated browser profile.
const {chromium}=require('playwright');
const {spawn}=require('node:child_process');
const assert=require('node:assert/strict');
const path=require('node:path');
(async()=>{
  const proc=spawn(path.resolve(process.argv[2]),['studio','-no-open'],{windowsHide:true});
  const errors=[];let browser;
  try{
    const url=await new Promise((resolve,reject)=>{
      let out='';
      proc.on('error',reject);proc.once('exit',code=>reject(Error('Studio stopped with '+code)));
      proc.stdout.on('data',b=>{out+=b;const address=out.match(/http:\/\/127\.0\.0\.1:\d+\//);if(address)resolve(address[0])});
      proc.stderr.on('data',b=>console.error(b.toString().slice(-300)));
    });
    browser=await chromium.launch({channel:'msedge',headless:true});
    const page=await browser.newPage({viewport:{width:1440,height:900}});
    page.setDefaultTimeout(30000);
    page.on('pageerror',e=>{errors.push(e.message);console.error('Browser error',e.message)});
    page.on('request',r=>{if(/^https?:/.test(r.url())&&!r.url().startsWith(url))errors.push('Unexpected network request')});
    page.on('console',msg=>{if(msg.type()==='error')console.error(msg.text().slice(0,145))});
    const click=sel=>page.locator(sel).click();
    const button=name=>page.getByRole('button',{name,exact:true}).click();
    await page.goto(url,{timeout:90000});
    await page.getByText(/Portrait ready/).waitFor({timeout:90000});
    assert.equal(await page.locator('#strip button').count(),6);
    await click('#sceneRoom');await click('#add');
    assert.equal(await page.locator('#strip button').count(),7);
    await click('#toggleKey');await click('#forward');await click('#forward');
    const slider=page.locator('input[name=x]');
    await slider.focus();await page.keyboard.press('ArrowRight');
    assert.equal(await page.locator('.diamond').count(),2);
    await button('Shape');await page.locator('input[name=twist]').focus();await page.keyboard.press('ArrowRight');
    await button('Material');await page.screenshot({path:'out/scene-ui.png'});
    await click('#play');await page.waitForTimeout(600);await click('#play');
    await page.locator('select[aria-label=Primitive]').selectOption('Box');await button('+ Add');
    await button('Shape');assert.ok(await page.locator('input[name=bevel]').isVisible());
    await button('Remove part');await click('#undo');assert.equal(await page.locator('.treeNode').count(),5);
    await click('#redo');assert.equal(await page.locator('.treeNode').count(),4);
    await page.locator('#strip button').nth(3).click();
    await button('Edit this shot in 3D');await page.getByText(/Live 3D enabled/).waitFor();
    assert.ok(await page.locator('.meshNode').count()>0);
    await page.locator('.meshNode').first().click();
    await button('Hide mesh');await button('Show mesh');
    await page.screenshot({path:'out/shot-ui.png'});
    await click('#mixRoom');await button('Levels');
    assert.ok(await page.locator('input[name=dialogueGain]').isVisible());
    await page.locator('#strip button').nth(6).click();
    await button('Voice');
    await page.locator('textarea[aria-label="Voiceover text"]').fill('नमस्ते दोस्तों।');
    await button('Generate at playhead');
    await page.locator('.cue.voice').waitFor({timeout:120000});
    await page.locator('#items button').filter({hasText:'hindi.wav'}).first().click();
    await page.locator('.cue.sound').waitFor();
    await button('Mute');await button('Mute');await button('Solo');await button('Solo');
    await click('#play');await page.waitForTimeout(570);await click('#play');
    await button('Split layer at playhead');assert.equal(await page.locator('.cue.sound').count(),2);
    await page.screenshot({path:'out/mixer-ui.png'});
    await click('#cutRoom');
    const download=page.waitForEvent('download');await click('#save');
    const jsonPath=await (await download).path();
    const fs=require('node:fs'),saved=JSON.parse(fs.readFileSync(jsonPath,'utf8'));
    assert.equal(saved.takes.length,1);assert.equal(Buffer.from(saved.takes[0].data,'base64').toString('ascii',0,4),'RIFF');
    await page.evaluate(name=>library.delete(name),saved.takes[0].name);
    await page.locator('#files').setInputFiles({name:'orbit-edit.json',mimeType:'application/json',buffer:fs.readFileSync(jsonPath)});
    await page.waitForFunction(name=>library.get(name)?.take?.size>44,saved.takes[0].name);
    await page.getByText(/Edit loaded|Project loaded/).waitFor();
    assert.equal(await page.locator('#strip button').count(),7);
    assert.equal(await page.evaluate(()=>{checkProject(JSON.parse(JSON.stringify(project)));return project.cues.length}),3);
    for(const width of [1280,960,720,390]){
      await page.setViewportSize({width,height:width===390?844:720});
      for(const id of ['sceneRoom','mixRoom','cutRoom']){
        await click('#'+id);
        assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'Horizontal overflow at '+width+' in '+id);
      }
    }
    assert.deepEqual(errors,[]);
    console.log('Passed live scene, mesh selection, keys, materials, shape edits, undo, real Hindi TTS, voice save and reopen, overlapping layers, split, solo, mute and responsive layouts.');
  }finally{
    if(browser)await browser.close();proc.kill();
  }
})().catch(e=>{console.error(e);process.exitCode=1});
