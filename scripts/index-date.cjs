// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
module.exports=async function indexDate(page,click){
  const panel=page.locator('#panel')
  const late='Morning shade and heat stress in the field'
  await page.setViewportSize({width:340,height:800})
  await require('./one-source.cjs')(page,click,'europepmc',false)
  for(const refresh of [false,true]){
    if(refresh)await click('Simulate discovery')
    await click('Preview selected routes')
    await panel.getByText('Approved order for this preview').waitFor()
    const preview=await panel.textContent()
    assert.ok(preview.includes('FIRST_PDATE:[2024-01-01 TO 2026-12-10]'))
    assert.equal(preview.includes('FIRST_IDATE:[2026-11-11 TO 2026-12-10]'),refresh)
    // Hold the saved-question read at a deterministic boundary. Both
    // snapshots have the first title, so that title alone cannot signal
    // that the refreshed list is ready for use.
    let release,waiting
    if(refresh){
      const saved=new URL('/v1/searches/*',page.url()).href
      const gate=new Promise(resolve=>{release=resolve})
      await page.route(saved,async route=>{
        const response=await route.fetch({maxRedirects:0})
        await gate
        await route.fulfill({response})
      },{times:1})
      waiting=page.waitForRequest(saved,{timeout:30000})
    }
    await click('Run simulation')
    if(refresh){
      try{
        await waiting
        assert.equal(await page.locator('#modal').evaluate(dialog=>dialog.open),true)
        assert.equal(await page.getByRole('button',{name:'Stop discovery'}).isDisabled(),true)
        await panel.getByText('Snapshot saved. Opening the new results…').waitFor()
      }finally{release()}
    }
    await page.locator('#modal').waitFor({state:'hidden',timeout:30000})
    await page.locator('#list').getByText('Noon heat exposure under shade').waitFor()
    assert.equal(await page.locator('#list').getByText(late).count(),refresh?1:0)
    const title='Noon heat exposure under shade'
    await page.locator('#list').getByText(title,{exact:true}).click()
    await page.locator('#reader').getByRole('heading',{name:title,exact:true}).waitFor()
    const words=refresh?'Check refreshed index':'Check first index'
    await click('Add interpretation')
    await panel.getByLabel('Your interpretation').fill(words)
    await panel.getByLabel('Rationale and limitations').fill('Check population before comparing studies.')
    await click('Save interpretation')
    await page.locator('#reader').getByText(new RegExp(words)).waitFor()
    await click('Findings')
    const card=panel.locator('.finding').filter({hasText:words})
    await card.getByText(refresh?/2 citations · Europe PMC · \d{4}-/:/0 citations · Europe PMC · \d{4}-/).waitFor()
    if(refresh){
      const first=panel.locator('.finding').filter({hasText:'Check first index'})
      assert.equal(await first.getByText(/Europe PMC · \d{4}-/).count(),0)
      await first.getByText(/From another snapshot/).waitFor()
    }
    assert.ok(await page.locator('#modal').evaluate(e=>e.scrollWidth<=e.clientWidth))
    await page.keyboard.press('Escape')
  }
  await click('Findings')
  await click('Timeline')
  const basis=panel.getByLabel('Date basis')
  await panel.getByText('2023',{exact:true}).waitFor()
  await basis.selectOption('indexed')
  await panel.getByText('2026-12-02',{exact:true}).waitFor()
  assert.doesNotMatch(await panel.innerText(),/2023-11-02/)
  await basis.selectOption('changed')
  assert.equal(await panel.getByText('Unknown',{exact:true}).count(),3)
  assert.equal(await page.locator('#modal').evaluate(e=>e.scrollWidth<=e.clientWidth),true)
  await page.keyboard.press('Escape')
  console.log('The 2026 deposit retained its 2023 publication year without a false edition change')
}
