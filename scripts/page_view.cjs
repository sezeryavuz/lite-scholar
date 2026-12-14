// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')

module.exports=async function comparePage(page,click,box){
  const path=/\/editions\/[^/]+\/page\?number=4$/
  const reader=page.locator('#reader')
  const confirm=reader.getByRole('button',{name:'I compared these words in context'})
  const canvas=reader.locator('canvas[aria-label*="Selected text: −2"]')
  const view=reader.getByRole('region',{name:/Page comparison/})
  const key=async name=>reader.getByRole('button',{name,exact:true}).press('Enter')
  let requests=0,release
  const gate=new Promise(resolve=>{release=resolve})
  const intercept=async route=>{
    requests++
    if(requests===2)return route.fulfill({status:503,json:{error:{code:'helper'}}})
    if(requests>2)return route.fallback()
    await gate
    await route.fulfill({status:403,json:{error:{code:'rights_denied'}}})
  }
  await page.route(path,intercept)
  try{
    const passage=/\/editions\/[^/]+\/passages\?section=Results&start=/
    await page.route(passage,async route=>{
      assert.equal(new URL(route.request().url()).origin,new URL(page.url()).origin)
      const response=await route.fetch({maxRedirects:0})
      const data=await response.json()
      data.locator.box=[0.9,0.6,0.1,0.7]
      await route.fulfill({json:data})
    },{times:1})
    await click('Inspect bytes')
    await reader.getByText(/No reliable page region/).waitFor()
    assert.ok(await confirm.isDisabled())
    assert.equal(requests,0)
    await click('Inspect bytes')
    await reader.getByText('Loading physical page 4…').waitFor()
    assert.ok(await confirm.isDisabled())
    assert.ok(await canvas.isHidden())
    // Supersede the pending inspection. A late denial for the discarded
    // request must not clear a fresh selection or enable confirmation.
    await click('Inspect bytes')
    await reader.getByText(/Page unavailable/).waitFor()
    const late=page.waitForResponse(r=>path.test(r.url())&&r.status()===403)
    release()
    await (await late).finished()
    assert.ok(await canvas.isHidden())
    assert.ok(await confirm.isDisabled())
    await key('Retry page')
    await canvas.waitFor()
    assert.ok(await confirm.isEnabled())
    await reader.getByText(/check the page before confirming/).waitFor()
    await reader.getByText('PDF extraction at import · mapped',{exact:true}).waitFor()
    const marked=()=>canvas.evaluate((c,[x,y,r,b])=>{
      const data=c.getContext('2d').getImageData(c.width*x-9,c.height*y-9,(r-x)*c.width+18,(b-y)*c.height+18).data
      for(let i=0;i<data.length;i+=4)if(data[i]===185&&data[i+1]===79&&data[i+2]===0)return true
      return false
    },box)
    assert.ok(await marked())
    await key('Hide highlight')
    assert.ok(!await marked())
    await key('Show highlight')
    assert.ok(await marked())
    for(const [width,height,smooth] of [[1390,1050,false],[320,760,false],[320,760,true]]){
      await page.setViewportSize({width,height})
      // Exercise the default and smooth scrolling preferences. Neither may
      // split the two axes or leave movement pending after the zoom.
      await view.evaluate((v,smooth)=>{
        v.style.scrollBehavior=smooth?'smooth':''
        return new Promise(resolve=>requestAnimationFrame(()=>resolve()))
      },smooth)
      await key('Enlarge region')
      const offsets=await canvas.evaluate(async(c,[x,y,r,b])=>{
        const v=c.parentElement
        const measure=()=>[(x+r)*c.clientWidth/2-v.scrollLeft-v.clientWidth/2,
          (y+b)*c.clientHeight/2-v.scrollTop-v.clientHeight/2,
          c.clientWidth/v.clientWidth,document.documentElement.scrollWidth>innerWidth]
        const first=measure()
        await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))
        return [first,measure()]
      },box)
      for(const [dx,dy,scale,overflow] of offsets){
        assert.ok(Math.abs(dx)<2&&Math.abs(dy)<2&&scale>=1.79&&!overflow,
          `Center the sign inside the magnified page (${width}px, smooth=${smooth}, dx=${dx}, dy=${dy}, scale=${scale}, overflow=${overflow})`)
      }
      await page.keyboard.press('Tab')
      await page.keyboard.press('Tab')
      assert.ok(await view.evaluate(node=>node===document.activeElement))
      const before=await view.evaluate(v=>[v.scrollLeft,v.scrollTop])
      await page.keyboard.press('ArrowLeft')
      await page.keyboard.press('ArrowDown')
      assert.ok(await view.evaluate((v,[x,y])=>v.scrollLeft<x&&v.scrollTop>y,before))
      await key('Fit page width')
      assert.ok(await view.evaluate(node=>node.scrollWidth<=node.clientWidth))
      assert.ok(await marked())
    }
    await view.evaluate(v=>v.style.scrollBehavior='')
    assert.equal(requests,3,'Only two selections and the explicit retry may request a page')
    console.log('Digital page · inverted region refused, retry before confirmation, signed cell, original pixels, keyboard pan and fit at two widths')
  }finally{
    release()
    await page.unroute(path,intercept)
    await page.setViewportSize({width:1390,height:1050})
  }
}

module.exports.denyOther=async function denyOther(page){
  const reader=page.locator('#reader')
  await reader.getByText(/verify identity and edition separately/).filter({visible:true}).first().waitFor()
  await reader.getByText('Inspect another page',{exact:true}).press('Enter')
  const open=()=>reader.getByRole('button',{name:'Open page',exact:true}).press('Enter')
  await open()
  await reader.getByRole('img',{name:'Physical page 4. Visual comparison only.'}).waitFor()
  const path=/\/editions\/[^/]+\/page\?number=4$/
  await page.route(path,route=>route.fulfill({status:403,json:{error:{code:'rights_denied'}}}),{times:1})
  await open()
  await page.locator('#message').getByText(/Page access changed/).waitFor()
  for(const id of ['#reader','#list','#queue','#panel'])assert.equal(await page.locator(id+' canvas,'+id+' mark').count(),0)
  await page.getByRole('button',{name:'Reopen snapshot'}).press('Enter')
  await page.locator('#coverage').getByText('Back to earlier snapshot').waitFor()
  await reader.getByText('Table to check',{exact:true}).waitFor()
  console.log('Repeated page required fresh access. A denied comparison cleared the current view.')
}
