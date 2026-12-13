// SPDX-License-Identifier: Apache-2.0
// Use only generated fake values. Keep them out of diagnostics and snapshots.
const assert = require('node:assert/strict')
const crypto = require('node:crypto')

module.exports = async (page, click) => {
  const values = [0,1].map(()=>'fixture-'+crypto.randomUUID())
  let leak = false, writes = 0, probes = 0
  const observe = request => {
    const url = new URL(request.url())
    const data = request.postData()||''
    for (const value of values) {
      if (request.url().includes(value) || JSON.stringify(request.headers()).includes(value)) leak=true
      if (data.includes(value)) {
        if (url.pathname!=='/v1/owner/provider-bindings'|| request.method()!=='POST') leak=true
        writes++
      }
    }
    if (url.pathname==='/v1/owner/provider-test') probes++
  }
  const inspect = msg => { if(values.some(v=>msg.text().includes(v)))leak=true }
  page.on('request',observe)
  page.on('console',inspect)
  await page.getByText('Session test · none configured',{exact:true}).click()
  const field=page.getByLabel(/^Test value/)
  assert.equal(await field.getAttribute('autocomplete'),'off')
  assert.equal(await field.getAttribute('type'),'password')
  const select=page.getByLabel('Synthetic profile',{exact:true})
  await field.fill(values[0])
  await select.selectOption('crossref_polite')
  assert.equal(await field.inputValue(),'')
  await field.fill(values[1])
  await page.evaluate(()=>window.dispatchEvent(new Event('pagehide')))
  assert.equal(await field.inputValue(),'')
  await select.selectOption('openalex')
  await field.fill(values[0])
  await click('Add test value')
  const configured=page.getByText(/^Session test · configured until/)
  await configured.click()
  assert.equal(probes,0)
  assert.equal(await field.inputValue(),'')
  await select.selectOption('crossref_polite')
  await field.fill(values[1])
  await click('Replace')
  await page.waitForFunction(()=>!document.querySelector('#panel details[open]'))
  await page.getByText('crossref_polite · contact · off',{exact:true}).click()
  await page.getByLabel(/^crossref_polite requested starts/).fill('2')
  await click('Review crossref_polite limit')
  await page.getByText(/effective 2\/s · 500 ms spacing/).waitFor()
  await click('Apply source limit')
  await configured.click()
  assert.equal(probes,0)
  await click('Preview test')
  await page.getByText(/500 ms between starts · earliest/).waitFor()
  await page.getByText(/1 attempt · 65536 bytes maximum/).waitFor()
  assert.equal(probes,1)
  await click('Confirm test')
  await page.getByText(/1 attempt · unverified/).waitFor()
  assert.equal(probes,2)
  await click('Close')
  await click('Settings')
  await page.getByText(/^Installation limits/).click()
  await click('Preview defaults')
  await page.getByText(/cancels pending grants/).waitFor()
  await click('Confirm limits')
  await configured.click()
  await click('Disconnect')
  await page.getByText('Session test · none configured',{exact:true}).waitFor()
  const state=await page.evaluate(async()=>({
    html:document.documentElement.innerHTML,
    cookies:document.cookie,local:Object.entries(localStorage),session:Object.entries(sessionStorage),
    indexed:await indexedDB.databases(),cache:await caches.keys(),workers:(await navigator.serviceWorker.getRegistrations()).length,
    history:history.state, resources:performance.getEntriesByType('resource').map(x=>x.name)
  }))
  if(values.some(v=>JSON.stringify(state).includes(v)))leak=true
  assert.equal(state.indexed.length+state.cache.length+state.workers,0)
  assert.equal(writes,2)
  assert.equal(probes,2)
  assert.equal(leak,false,'sensitive value escaped submission')
  page.off('request',observe)
  page.off('console',inspect)
  console.log('Session-only provider controls passed')
}
