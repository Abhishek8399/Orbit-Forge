// Browser-only smoke test. Provide Playwright in the verification environment.
const { chromium } = require('playwright');
const { pathToFileURL } = require('node:url');
const path = require('node:path');
const assert = require('node:assert/strict');
const fs = require('node:fs');

async function run(){
 const browser=await chromium.launch({channel:'msedge',headless:true});
 try{
  const page=await browser.newPage({viewport:{width:1440,height:900},acceptDownloads:true});
  const errors=[];
  page.on('pageerror',e=>errors.push(String(e)));
  page.on('console',m=>{if(m.type()==='error')errors.push(m.text().slice(0,180))});
  await page.goto(pathToFileURL(path.resolve(process.argv[2])).href);
  await page.waitForTimeout(1200);
  console.log('Startup', await page.locator('#notice').textContent(),errors.slice(0,2));
  const save=async name=>page.screenshot({path:'out/ui-'+name+'.png',fullPage:true});
  await save('desktop');
  assert.equal(await page.locator('#strip button').count(),5);
  const byId=id=>page.locator('#'+id);
  const tab=name=>page.locator('nav').getByRole('button',{name,exact:true});
  await byId('play').click();await page.waitForTimeout(500);await byId('play').click();
  const time=await byId('now').textContent();await byId('forward').click();
  assert.notEqual(time,await byId('now').textContent());
  await byId('split').click();assert.equal(await page.locator('#strip button').count(),6);
  await byId('undo').click();assert.equal(await page.locator('#strip button').count(),5);
  await byId('redo').click();assert.equal(await page.locator('#strip button').count(),6);
  await byId('remove').click();assert.equal(await page.locator('#strip button').count(),5);
  await byId('undo').click();await byId('undo').click();
  await tab('Title').click();await page.locator('textarea').fill('पहली बारिश · First rain');
  await tab('Color').click();await page.getByText('Warm evening',{exact:true}).click();
  await byId('guide').click();
  await tab('Audio').click();await page.locator('input[name=gain]').press('ArrowLeft');
  await tab('Acting').click();await page.locator('select[name=face]').selectOption('happy');
  await byId('review').click();assert.match(await byId('sheet').innerText(),/Render the 3D/);
  await page.keyboard.press('Escape');await byId('undo').click();
  await byId('format').selectOption('16:9');
  await save('wide');
  await byId('export').click();await page.locator('#close').click();
  const download=page.waitForEvent('download');
  await byId('still').click();await (await download).saveAs('out/frame-editor.png');
  assert.ok(fs.statSync('out/frame-editor.png').size>2000);
  const project=page.waitForEvent('download');await byId('save').click();
  await (await project).saveAs('out/edit-roundtrip.json');
  await byId('files').setInputFiles('out/edit-roundtrip.json');await page.waitForTimeout(160);
  assert.equal(await page.locator('#strip button').count(),5);
  await tab('Layers').click();await byId('files').setInputFiles('out/frame-editor.png');
  await page.waitForTimeout(250);assert.equal(await page.locator('select[name=overlay]').inputValue(),'frame-editor.png');
  await tab('Activity').click();await save('activity');
  for(const [width,height] of [[1280,720],[1024,620],[720,800],[390,844]]){
    await page.setViewportSize({width,height});await page.waitForTimeout(110);
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'horizontal overflow at '+width);
    await save(String(width));
  }
  await page.setViewportSize({width:1280,height:800});await tab('Picture').click();
  await byId('files').setInputFiles({name:'unreadable.json',mimeType:'application/json',buffer:Buffer.from('{')});
  await page.waitForTimeout(120);assert.ok((await byId('notice').textContent()).length>0);
  await byId('export').click();await page.getByText(/^Record (MP4|WEBM)$/).click();
  await page.waitForTimeout(600);await page.getByText('Cancel recording',{exact:true}).click();
  await page.waitForTimeout(250);assert.equal(await byId('window').isVisible(),false);
  if(process.argv.includes('--record')){
   const video=page.waitForEvent('download',{timeout:45000});await byId('export').click();
   await page.getByText(/^Record (MP4|WEBM)$/).click();const d=await video;
   await d.saveAs('out/'+d.suggestedFilename());
   console.log('Recorded',d.suggestedFilename(),fs.statSync('out/'+d.suggestedFilename()).size);
  }
  assert.deepEqual(errors,[]);console.log('Editor browser checks passed');
 }finally{await browser.close()}
}
run().catch(e=>{console.error(e);process.exitCode=1});
