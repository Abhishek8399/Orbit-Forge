// Exercise the actual loopback server with its bundled film, including regeneration.
const {chromium}=require('playwright');
const {spawn}=require('node:child_process');
const path=require('node:path'),assert=require('node:assert/strict');
(async()=>{
 const proc=spawn(path.resolve(process.argv[2]),['studio','-no-open'],{windowsHide:true});
 let browser;
 try{
  const url=await new Promise((resolve,reject)=>{
    proc.on('error',reject);proc.once('exit',code=>reject(Error('Editor stopped with '+code)));
    let out='';proc.stdout.on('data',b=>{out+=b;const m=out.match(/http:\/\/127\.0\.0\.1:\d+\//);if(m)resolve(m[0])});
  });
  browser=await chromium.launch({channel:'msedge',headless:true});
  const page=await browser.newPage({viewport:{width:1440,height:900}});
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  page.on('request',r=>{if(/^https?:/.test(r.url())&&!r.url().startsWith(url))errors.push('Unexpected remote request')});
  page.setDefaultTimeout(30000);
  const click=s=>page.locator(s).click(),nav=s=>page.locator('nav').getByText(s,{exact:true}).click();
  await page.goto(url,{timeout:90000});
  await page.getByText(/Portrait ready/).waitFor({timeout:90000});
  await click('#generate');await page.getByText(/Local setup required/).waitFor();
  assert.ok(await page.getByRole('button',{name:'Generate and append'}).isDisabled());
  await page.screenshot({path:'out/generate-ui.png'});await click('#close');
  await click('#focus');assert.equal(await page.locator('aside').isVisible(),false);await click('#focus');
  await page.locator('#strip button').nth(2).click();
  await page.locator('#format').selectOption('16:9');
  await click('#split');await nav('Title');
  await page.locator('textarea[name=caption]').fill('Keep this cut');
  await click('#mixRoom');await page.getByRole('button',{name:'Levels',exact:true}).click();
  await page.locator('input[name=dialogueGain]').press('ArrowLeft');
  await click('#cutRoom');await nav('Acting');
  await page.locator('select[name=face]').selectOption('happy');
  const summary=()=>page.evaluate(()=>[project.clips.length,project.format,chosen().id,chosen().caption,chosen().dialogueGain,chosen().in,chosen().out]);
  const before=await summary();
  assert.equal(before[0],7);assert.equal(before[4],99);
  await page.getByRole('button',{name:'Render updated shots'}).click();
  await page.waitForFunction(()=>!busy,null,{timeout:220000});
  const msg=await page.locator('#notice').innerText();
  assert.match(msg,/Updated shots loaded/,msg);
  assert.deepEqual(await summary(),before);
  assert.ok(await page.evaluate(()=>!!chosen().stemPrefix&&!!canEditShot(chosen())&&!deliveryErrors().length));
  const event=page.waitForEvent('download',{timeout:90000});await click('#save');
  const dl=await event;assert.ok(dl.suggestedFilename().endsWith('.orbit'));
  await click('#undo');assert.ok(await page.evaluate(()=>project.needsRender&&!chosen().stemPrefix));
  await click('#redo');assert.deepEqual(await summary(),before);
  page.once('dialog',d=>d.accept());
  const file=path.join(path.dirname(await dl.path()),'reel.orbit');
  await dl.saveAs(file);await page.locator('#files').setInputFiles(file);
  await page.getByText(/Project restored/).waitFor({timeout:90000});
  await page.locator('#strip button').nth(3).click();assert.deepEqual(await summary(),before);
  assert.ok(await page.evaluate(()=>!!canEditShot(chosen())&&!deliveryErrors().length));
  assert.deepEqual(errors,[]);
  console.log('Passed local retake, preserved clip ID, picture, mix, title, trims, undo and portable recovery. LTX unavailable state verified.');
 }finally{if(browser)await browser.close();proc.kill()}
})().catch(e=>{console.error(e);process.exitCode=1});
