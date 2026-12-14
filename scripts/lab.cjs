// SPDX-License-Identifier: Apache-2.0
// Fresh browser contexts share only a deliberately issued, short-lived token.
const assert = require('node:assert/strict')
module.exports = async function checkPanel(browser,owner,origin) {
  const pages=[]
  const click=(page,name)=>page.getByRole('button',{name,exact:true}).click()
  async function open(role,alias) {
    await click(owner,'Settings')
    await click(owner,'Snapshot access')
    await owner.getByLabel('Access level').selectOption(role)
    await owner.getByLabel('Local alias').fill(alias)
    await owner.getByLabel('Allow selected passage reads').check()
    await click(owner,'Issue short-lived token')
    const input=owner.getByLabel('One-time display')
    const token=await input.inputValue()
    await owner.keyboard.press('Escape')
    const page=await browser.newPage({viewport:{width:390,height:844},reducedMotion:'reduce'})
    pages.push(page)
    page.setDefaultTimeout(5000)
    await page.route('**/*',r=>new URL(r.request().url()).origin===origin?r.continue():r.abort())
    await page.goto(origin)
    await page.getByText('Open a shared snapshot').click()
    await page.fill('#token',token)
    await click(page,'Use token')
    await page.locator('#limited h1').waitFor()
    assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0)
    assert.equal(await page.locator('nav').isVisible(),false)
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=390),true)
    return page
  }
  try {
    for(const [alias,action,reason] of [['north','include','outdoor plot'],['south','exclude','unconfirmed design']]){
      const page=await open('reviewer',alias)
      const item=page.locator('#limited article').first()
      await item.getByText('Inspect record').click()
      await item.getByLabel('Section heading').fill('Results')
      await item.getByText('Read passage').click()
      await item.getByText(/2 C in plot A/).waitFor()
      if(alias==='south') assert.ok(!(await page.innerText('body')).includes('outdoor plot ·'))
      await item.getByLabel('Decision').selectOption(action)
      await item.getByLabel('Reason').fill(reason)
      await item.getByText('Save independently').click()
      await item.getByText('title · recorded').waitFor()
      if(alias==='south') assert.ok(!(await item.innerText()).includes('include · outdoor plot'))
    }
    const judge=await open('adjudicator','judge')
    await judge.getByText('title · disagreement').waitFor()
    await judge.getByLabel('Decision').selectOption('uncertain')
    await judge.getByLabel('Reason').fill('Need field design and sampling details')
    await click(judge,'Resolve disagreement')
    await judge.getByText('No unresolved disagreements.').waitFor()
    await click(judge,'End access')
    await judge.waitForSelector('#welcome:visible')
    await click(owner,'Settings')
    await click(owner,'Snapshot access')
    await owner.getByLabel('Actor to revoke').fill('lab_north')
    await click(owner,'Revoke actor')
    await owner.getByText('Revocation request processed').waitFor()
    await owner.keyboard.press('Escape')
    await click(pages[0],'Reload decisions')
    await pages[0].getByText(/Shared view closed/).waitFor()
    assert.equal(await pages[0].locator('#limited').innerText(),'')
    assert.equal(await pages[0].locator('#welcome').isVisible(),true)
    assert.ok(!(await pages[0].innerText('body')).includes('2 C in plot A'))
    console.log('Independent decisions, adjudication and removal of revoked browser views passed')
  } finally {
    await Promise.all(pages.map(p=>p.close()))
  }
}
