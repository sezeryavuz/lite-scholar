// SPDX-License-Identifier: Apache-2.0
// Receive the single-use code by pipe only. Never include test state in errors.
const {chromium}=require('playwright')
const {createInterface}=require('node:readline')
const assert=require('node:assert/strict')
const {once}=require('node:events')

async function observe(){
  const input=createInterface({input:process.stdin})
  const [line]=await once(input,'line')
  const [origin,code]=JSON.parse(line)
  assert.match(origin,/^http:\/\/127\.0\.0\.1:\d+$/)
  const browser=await chromium.launch({channel:process.env.CHROME_CHANNEL||'chrome',args:['--disable-background-networking','--disable-sync','--disable-component-update']})
  try{
    const context=await browser.newContext({serviceWorkers:'block',reducedMotion:'reduce'})
    context.setDefaultTimeout(10000)
    let external=0, errors=0
    await context.route('**/*',route=>{
      if (new URL(route.request().url()).origin!==origin){
        external++
        return route.abort()
      }
      return route.continue()
    })
    context.on('weberror',()=>errors++)
    const page=await context.newPage()
    await page.goto(origin)
    await page.fill('#code',code)
    await page.press('#code','Enter')
    const reader=page.locator('#reader')
    await reader.locator('mark').waitFor()
    assert.equal(await reader.locator('mark').textContent(),'[ Shade reduced noon canopy temperature by 2 C in plot A. ]')
    assert.match(await reader.innerText(),/Results ¶1 · page 1 · bytes \[8, 63\)/)
    assert.match(await page.innerText('#coverage'),/Partial/)
    assert.equal(await page.inputValue('#runs'),'s1')
    const details=reader.locator('details').filter({hasText:'Source and quotation hashes'})
    await details.locator('summary').press('Enter')
    await details.locator('code').waitFor()
    assert.equal(await details.locator('code').textContent(),[
      'fad81859902770b919832147c5ade33440768818b5d4a3840e03b6af3fbcad01',
      '669443d0ae786f8a6a748745ecc39256fb14f0d4d2528d11dea27d0871c8e34b'
    ].join('\n'))
    process.stdout.write(browser.version()+'\n')
    await once(input,'close')
    assert.equal(external+errors,0)
  }finally{
    await browser.close()
  }
}
observe().catch(()=>{process.exitCode=1;process.stdin.destroy()})
