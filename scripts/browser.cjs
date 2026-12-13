// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
const fs=require('node:fs'),os=require('node:os'),path=require('node:path')
const {spawn,execFileSync}=require('node:child_process')
const {chromium}=require('playwright')
const {once}=require('node:events')
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'lite-scholar-test-'))
const bin='bin/lite-scholar'
const app=spawn(bin,['serve','--port','0','--data',dir],{stdio:['ignore','pipe','inherit']})
const shots=process.env.CAPTURE
async function main(){
  let line=''
  for await (const chunk of app.stdout){line+=chunk;if(line.includes('code:'))break}
  const [,origin,code]=line.match(/Open (http:\/\/127.0.0.1:\d+)\nOne-time local code: (\S+)/)
  const browser=await chromium.launch({channel:process.env.CHROME_CHANNEL||'chrome',args:['--disable-background-networking','--disable-sync','--disable-component-update']})
  try{
    const page=await browser.newPage({viewport:{width:1390,height:1050},reducedMotion:'reduce'})
    page.setDefaultTimeout(5000)
    let external=0
    const errors=[]
    page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/*',route=>{
      if(new URL(route.request().url()).origin!==origin){external++;return route.abort()}
      return route.continue()
    })
    const click=name=>page.getByRole('button',{name,exact:true}).click()
    const shot=async name=>{if(shots)await page.screenshot({path:path.join(shots,name+'.png')})}
    await page.goto(origin)
    await page.fill('#code',code)
    await page.press('#code','Enter')
    await click('Open synthetic study')
    await page.waitForSelector('#reader mark')
    assert.equal(await page.textContent('mark'),'[ Shade reduced noon canopy temperature by 2 C in plot A. ]')
    assert.match(await page.innerText('#coverage'),/Partial/)
    await shot('library')
    await click('Changes')
    await page.getByText('coverage gap',{exact:true}).waitFor()
    await shot('changes')
    await page.keyboard.press('Escape')
    await click('Export')
    await click('Local bundle')
    const download=page.waitForEvent('download')
    await click('Confirm and download')
    const file=fs.readFileSync(await (await download).path())
    const cli=execFileSync(bin,['example','--data',path.join(dir,'separate')])
    assert.ok(file.equals(cli),'UI and separate offline installation differ')
    await page.keyboard.press('Escape')
    await page.selectOption('#runs','s0')
    await page.getByText(/3 C in plot A/).first().waitFor()
    await page.selectOption('#runs','s1')
    await page.waitForSelector('#reader mark')
    await click('Settings')
    await page.getByText('Settings → Providers').waitFor()
    await page.keyboard.press('Escape')
    assert.deepEqual(await page.evaluate(()=>[localStorage.length,sessionStorage.length,document.cookie]),[0,0,''])
    await page.setViewportSize({width:320,height:760})
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=320),'narrow overflow')
    await page.emulateMedia({colorScheme:'dark'})
    await shot('narrow')
    await page.focus('#query')
    await page.keyboard.press('Tab')
    assert.equal(await page.evaluate(()=>document.activeElement.id),'method')
    await page.fill('#query','nosuchphrase')
    await page.selectOption('#method','literal')
    await click('Search locally')
    await page.getByText('No local matches').waitFor()
    assert.equal(external,0)
    assert.deepEqual(errors,[])
    console.log('Browser passed · keyboard, 320px, history, denied external routes and identical canonical file')
  }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1}).finally(async()=>{
 if(app.exitCode===null){app.kill();await once(app,'exit')}
 fs.rmSync(dir,{recursive:true,force:true})
})
