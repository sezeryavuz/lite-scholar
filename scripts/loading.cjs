// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')

module.exports=async function loading(page,click){
  const panel=page.locator('#panel')
  const pattern=new URL('/v1/searches/*',page.url()).href
  const seed=async source=>{
    await click('New question')
    await require('./one-source.cjs')(page,click,source,false)
    await click('Preview selected routes')
    await panel.getByText('Approved order for this preview').waitFor()
  }
  await seed('mit')
  await page.route(pattern,r=>r.fulfill({status:503,json:{error:{code:'offline_read'}}}),{times:1})
  await click('Run simulation')
  await panel.getByText('Snapshot saved. Reopen it from Library to try again.').waitFor()
  await page.locator('#error').getByText(/offline_read/).waitFor()
  await page.keyboard.press('Escape')
  await click('Library')
  await panel.getByRole('button',{name:/Which field reports/}).first().click()
  await page.locator('#list').getByText('Canopy shade trial and noon temperatures').waitFor()

  // A dismissed load cannot open a one-time review over a newer question.
  await seed('unpaywall')
  let release
  const gate=new Promise(resolve=>{release=resolve})
  await page.route(pattern,async route=>{
    const response=await route.fetch({maxRedirects:0})
    await gate
    await route.fulfill({response})
  },{times:1})
  const received=page.waitForRequest(pattern)
  await click('Run simulation')
  const sent=await received
  const delayed=page.waitForResponse(sent.url())
  try{
    await panel.getByText('Snapshot saved. Opening the new results…').waitFor()
    await page.keyboard.press('Escape')
    await click('New question')
  }finally{release()}
  await (await delayed).finished()
  await page.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done))))
  assert.equal(await page.locator('#modal').evaluate(n=>n.open),false)
  assert.equal(await page.locator('#mode').textContent(),'New local question')
  assert.doesNotMatch(await page.locator('body').textContent(),/Possible copies|Accepted manuscript · repository/)
  console.log('Saved-question failure, Library recovery and dismissed transient review passed')
}
