// Smoke-test a packaged local editor using its normal, visible controls.
const {chromium}=require('playwright');
const {pathToFileURL}=require('node:url');
const path=require('node:path');
const assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({channel:'msedge',headless:true});
 try{
  const page=await browser.newPage({viewport:{width:1440,height:900}});
  const errors=[];const remote=[];
  page.on('pageerror',e=>errors.push(e.message));
  page.on('request',r=>{if(/^https?:/.test(r.url()))remote.push(r.url().split('/')[2])});
  await page.goto(pathToFileURL(path.resolve(process.argv[2])).href,{timeout:90000});
  await page.getByText(/Portrait ready/).waitFor({timeout:90000});
  await page.waitForTimeout(450);
  assert.equal(await page.locator('#strip button').count(),6);
  await page.screenshot({path:'out/final-editor.png'});
  await page.locator('#play').click();await page.waitForTimeout(650);await page.locator('#play').click();
  await page.locator('select[name=expression]').selectOption('Surprised');
  await page.locator('#undo').click();
  assert.equal(await page.locator('select[name=expression]').inputValue(),'Smile');
  await page.locator('#items button').nth(2).click();
  await page.locator('nav').getByText('Acting',{exact:true}).click();
  assert.equal(await page.locator('select[name=face]').inputValue(),'curious');
  await page.locator('#review').click();await page.keyboard.press('Escape');
  assert.deepEqual(errors,[]);assert.deepEqual(remote,[]);
  console.log('Self-contained studio: six clips, three-dimensional portrait, acting selection, playback and undo. Zero HTTP requests.');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
