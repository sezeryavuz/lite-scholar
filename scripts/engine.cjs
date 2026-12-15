// SPDX-License-Identifier: Apache-2.0
// Authored local records only. No external requests, accounts or models.
'use strict'
const assert=require('node:assert/strict')
const fs=require('node:fs'),os=require('node:os'),path=require('node:path')
const {spawn}=require('node:child_process')
const {once}=require('node:events')
const {chromium}=require('playwright')
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'lite-scholar-dev-browser-'))
const binary=process.env.LITE_BIN||'bin/lite-scholar'
const shots=process.env.CAPTURE
const article='Title: Canopy temperature under shade\nAuthors: A. Example; L. Example\nDate: 2026-05\nDOI: 10.0000/canopy\nLanguage: en\nResults\nShade reduced noon canopy temperature by 2 C in plot A.'
const records=[
  {id:'b',title:'Noon canopy temperature in an unshaded plot',type:'article-journal',author:[{literal:'B. Example'}],abstract:'The paired comparison did not detect a temperature difference.',issued:{'date-parts':[[2025,11,1]]}},
  {id:'a',title:'Canopy observations and sensor calibration',type:'dataset',issued:{'date-parts':[[2024]]}},
  {id:'d',title:'Variation in tree cover and mean surface temperature',type:'manuscript',issued:{'date-parts':[[2023]]}}]
async function exercise(browser,reopen,preview=false){
  const args=['serve','--port','0','--data',preview?path.join(dir,'preview'):dir]
  // Verify disclosure and revocation in a new library behind a second
  // network boundary. Never send the confirmation that would start a job.
  if(preview)args.push('--connect','arxiv,crossref,datacite')
  const deny='(version 1)(allow default)(deny network-outbound)(allow network-outbound (remote ip "localhost:*"))'
  const proc=spawn(preview?'/usr/bin/sandbox-exec':binary,preview?['-p',deny,binary,...args]:args,{stdio:['ignore','pipe','inherit']})
  const context=await browser.newContext({viewport:{width:1390,height:1050},reducedMotion:'reduce'})
  context.setDefaultTimeout(6500)
  const page=await context.newPage()
  const failures=[]
  page.on('pageerror',err=>failures.push(err.message))
  const click=name=>page.getByRole('button',{name,exact:true}).click()
  const nav=name=>page.locator('nav').getByRole('button',{name,exact:true}).click()
  const check=async name=>{
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,name)
    assert.deepEqual(failures,[])
    assert.doesNotMatch(await page.locator('body').innerText(),/synthetic study|simulate discovery|offline exercise|test value|fixture-|simulation calendar/i)
    if(shots&&name)await page.screenshot({path:path.join(shots,name+'.png')})
  }
  try{
    let line=''
    for await(const c of proc.stdout){line+=c;if(line.includes('code:'))break}
    const [,origin,code]=line.match(/Open (http:\/\/127\.0\.0\.1:\d+)\nOne-time local code: (\S+)/)
    await context.route('**/*',r=>{
      if(new URL(r.request().url()).origin!==origin){failures.push('outbound');return r.abort()}
      return r.continue()
    })
    await page.goto(origin)
    await page.fill('#code',code);await page.press('#code','Enter')
    await page.locator('#topic').waitFor()
    assert.equal(await page.locator('nav button').count(),4)
    if(preview){
      await page.fill('#topic','Canopy observations')
      await page.press('#topic','Enter')
      await page.getByRole('button',{name:'Approve and search'}).waitFor()
      assert.match(await page.locator('#panel').innerText(),/arXiv · Crossref · DataCite/)
      await check('preview')
      await click('Search library only')
      await page.getByText('No local matches').waitFor()
      await nav('Settings')
      await click('Application access')
      await page.getByText('Allow one public search',{exact:true}).click()
      await page.getByLabel('Exact public question or DOI').fill('Canopy observations')
      await page.locator('#panel').getByLabel('arXiv',{exact:true}).check()
      await page.locator('#panel').getByLabel('Crossref',{exact:true}).check()
      await click('Grant access')
      assert.match(await page.locator('#error').innerText(),/Review and approve/)
      await page.getByLabel('Allow this client to disclose the public terms once').check()
      await click('Grant access')
      await page.getByText(/research:public/).waitFor()
      await click('Revoke this client')
      await page.getByText('Access revoked').waitFor()
      await click('Close')
      assert.equal((await (await page.request.get(origin+'/v1/usage')).json()).used.Attempts,0)
      await check()
      return
    }
    if(reopen){
      await nav('Activity')
      await page.locator('.history button').filter({hasText:'shade canopy temperature'}).first().click()
      await page.locator('#reader h2').waitFor()
      assert.equal(await page.locator('#list button').count(),4)
      await check()
      return
    }
    assert.equal(await page.locator('.history').count(),0)
    await check('search')
    await page.fill('#topic','shade canopy temperature')
    await page.press('#topic','Enter')
    await page.getByText('No local matches').waitFor()
    await nav('Library')
    await page.setInputFiles('#uploads',[
      {name:'article.txt',mimeType:'text/plain',buffer:Buffer.from(article)},
      {name:'entries.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(records))}])
    await page.getByLabel(/I can store/).check()
    await page.locator('summary').filter({hasText:'Permissions and optional'}).click()
    await page.getByLabel('Allow quotation').check()
    await click('Import')
    await click('View library')
    await page.locator('.shelf strong').first().waitFor()
    assert.equal(await page.locator('.shelf strong').count(),4)
    await check('library')
    await page.getByText('Canopy temperature under shade',{exact:true}).click()
    await page.getByText('Metadata and versions',{exact:true}).click()
    await page.getByText('title — document label').waitFor()
    await click('Close')
    await nav('Search')
    await page.fill('#topic','shade canopy temperature')
    await page.press('#topic','Enter')
    await page.locator('#reader h2').waitFor()
    await page.locator('#list strong').filter({hasText:'Canopy temperature under shade'}).click()
    await page.getByText('Locate another passage').click()
    await page.getByLabel('Section heading').fill('Results')
    await click('Inspect bytes')
    await page.locator('#reader mark').filter({hasText:/Shade reduced noon/}).waitFor()
    await page.getByText('Locate another passage').click()
    await click('I compared these words in context')
    await page.getByText(/Verified quotation/).first().waitFor()
    await page.evaluate(()=>window.scrollTo(0,0))
    await check('reader')
    await page.setViewportSize({width:320,height:760})
    await page.evaluate(()=>window.scrollTo(0,0))
    await check('narrow')
    await page.emulateMedia({colorScheme:'dark'})
    await page.setViewportSize({width:1390,height:1050})
    await click('Screening')
    await page.locator('#queue').waitFor()
    await check('table')
    await click('Screening')
    await click('Export');await click('Local bundle')
    await page.getByRole('button',{name:'Confirm and download'}).waitFor()
    await click('Close')
    await nav('Activity')
    await page.locator('.history').waitFor()
    await check('activity')
    await page.emulateMedia({colorScheme:'light'})
    await nav('Settings')
    await page.getByText('Usage and storage').waitFor()
    await check('settings')
    await click('Application access')
    await click('Grant access')
    await click('Revoke this client')
    await page.getByText('Access revoked').waitFor()
    await click('Close')
    await page.setViewportSize({width:375,height:780})
    await nav('Search');await page.locator('#topic').waitFor()
    await check()
    assert.deepEqual(await page.evaluate(()=>[localStorage.length,sessionStorage.length]),[0,0])
    assert.equal((await (await page.request.get(origin+'/v1/usage')).json()).used.Attempts,0)
  }catch(e){
    console.error('Browser check failed',failures,await page.locator('#error').textContent(),await page.locator('#message').textContent())
    throw e
  }finally{
    await context.close()
    if(proc.exitCode===null){const done=once(proc,'exit');proc.kill('SIGTERM');await done}
  }
}
;(async()=>{
  const browser=await chromium.launch({channel:process.env.CHROME_CHANNEL||'chrome',args:['--disable-background-networking','--disable-sync','--disable-component-update']})
  try{
    await exercise(browser,false)
    await exercise(browser,true)
    if(process.platform==='darwin')await exercise(browser,false,true)
    console.log('Production browser, local intake, review, grant, restart and zero external requests passed')
  }
  finally{await browser.close();fs.rmSync(dir,{recursive:true,force:true})}
})().catch(e=>{console.error(e);process.exitCode=1})
