// SPDX-License-Identifier: Apache-2.0
// Generate the assignment locally. Never open an HTML file sent by a reviewer.
const assert = require('node:assert/strict')
const {createHash} = require('node:crypto')
const {execFileSync} = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const os = require('node:os')
const {pathToFileURL} = require('node:url')
const {chromium} = require('playwright')

const sha = bytes => createHash('sha256').update(bytes).digest('hex')
const root = fs.mkdtempSync(path.join(os.tmpdir(), 'lite-scholar-pages-'))
const file = name => path.join(root, name)
const command = (...args) => execFileSync('python3', ['-B','scripts/page_review.py',...args],
  {timeout:630000,stdio:['ignore','pipe','pipe']})
const write = (name, data) => fs.writeFileSync(file(name),data,{mode:0o600,flag:'wx'})

function disputes(packet, digest) {
  const rows = packet.items.map(item => ({case:item.case, first_page:0,
    region:'uncertain', labels:item.table ? 'uncertain' : 'na', reason:'Simulated vote.'}))
  const mock = {schema:'page-votes/1', reviewer:'test-a', packet_sha256:digest, rows}
  const first = JSON.stringify(mock)
  write('a', first)
  mock.reviewer = 'test-b'
  rows[0].first_page = 1
  rows[0].region = 'differs'
  rows[1].labels = 'differs'
  const second = JSON.stringify(mock)
  write('b', second)
  const evaluate = (other, out, pin=digest) => command('--packet',file('work/packet.json'),'--digest',pin,
    '--compare',file('a'),file(other),'--out',file(out))
  evaluate('b', 'audit')
  const audit = JSON.parse(fs.readFileSync(file('audit')))
  assert.deepEqual(audit.sheets_sha256,[sha(first),sha(second)])
  assert.equal(audit.approval,'pending independent adjudication')
  assert.deepEqual(audit.disagreements,rows.slice(0,2).map(v=>v.case))
  assert.deepEqual(audit.differences,audit.disagreements)
  assert.equal(audit.page_miss.length,80)
  assert.equal(audit.uncertain.length,80)
  assert.ok(!JSON.stringify(audit).includes('Simulated vote.'))
  const cases = [first,second.slice(0,-1)+',"rows":[]}',second.replace('"first_page":1','"first_page":true'),
    second.replace(rows[0].case,rows[1].case),second.replace('"labels":"na"','"labels":"uncertain"'),
    second.replace(digest,'wrong'),second.replace('Simulated vote.',''),second.replace('differs','certain'),
    JSON.stringify({...mock,rows:rows.slice(1)}),JSON.stringify({...mock,note:'extra'}),
    '"'.repeat(270000),'['.repeat(60000)]
  for (const [i,data] of cases.entries()) {
    write('bad'+i,data)
    assert.throws(()=>evaluate('bad'+i,'unexpected'))
    assert.equal(fs.existsSync(file('unexpected')),false)
  }
  fs.symlinkSync(file('b'),file('linked'))
  for (const other of ['a','linked']) assert.throws(()=>evaluate(other,'unexpected'))
  assert.throws(()=>evaluate('b','unexpected','0'.repeat(64)))
  assert.throws(()=>evaluate('b','a'))
  assert.equal(fs.existsSync(file('unexpected')),false)
  assert.equal(sha(fs.readFileSync(file('a'))),sha(first))
  assert.equal(sha(fs.readFileSync(file('b'))),sha(second))
}

async function exercise() {
  command('--out',file('work'))
  const raw = fs.readFileSync(file('work/packet.json'))
  const packet = JSON.parse(raw)
  const digest = sha(raw)
  assert.equal(packet.items.length,80)
  assert.equal(packet.items.filter(v=>v.table).length,50)
  const sums = fs.readFileSync(file('work/SHA256SUMS'),'utf8').trim().split('\n')
  const expected = ['packet.json','review.html',...packet.sources.map(s=>'sources/'+s.id+'.pdf')]
  for (const src of packet.sources) {
    const stem = 'work/sources/'+src.id
    expected.push('sources/'+src.id+'.txt')
    assert.equal(sha(fs.readFileSync(file(stem+'.pdf'))),src.pdf_sha256)
    const text = fs.readFileSync(file(stem+'.txt'))
    assert.equal(sha(text),src.text_sha256)
    for (const link of packet.items.filter(entry=>entry.source===src.id)) {
      const [lo,hi] = link.utf8_bytes
      const slice = text.subarray(lo,hi)
      assert.equal(slice.toString(),link.text)
      assert.equal(sha(slice),link.quote_sha256)
      assert.equal(text.subarray(0,lo).toString().split('\f').length,link.page)
    }
  }
  assert.equal(sums.length,102)
  for (const [i,name] of expected.entries()) assert.equal(sums[i],sha(fs.readFileSync(file('work/'+name)))+'  '+name)
  disputes(packet,digest)
  const url = pathToFileURL(file('work/review.html')).href
  const browser = await chromium.launch({channel:process.env.CHROME_CHANNEL || 'chrome',
    args:['--disable-background-networking','--disable-sync','--disable-component-update']})
  try {
    const context = await browser.newContext({offline:true,acceptDownloads:true,viewport:{width:1180,height:820}})
    context.setDefaultTimeout(10000)
    let external = 0, errors = 0, downloads = 0
    context.on('request', r => { if (r.url() !== url && !r.url().startsWith('data:image/png;base64,')) external++ })
    context.on('weberror',()=>{errors++})
    await context.route('**/*',route=>route.request().url() === url ? route.continue() : route.abort())
    const page = await context.newPage()
    page.on('download',()=>{downloads++})
    const get = id => page.locator('#'+id)
    const press = id => get(id).press('Enter')
    const visible = id => get(id).waitFor({state:'visible'})
    const fits = async () => assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
    const ready = async () => {
      await page.goto(url)
      await visible('work')
      await visible('page')
      assert.equal(await get('digest').textContent(),digest)
      assert.equal(await get('second').isVisible(),false)
      assert.equal(await get('suggestion').textContent(),'')
      assert.equal(await get('outline').isVisible(),false)
    }
    await ready()
    // Visit every bitmap and verify the same digest and dimensions the browser uses.
    const inspected = await page.evaluate(async()=>{
      const pages = document.getElementById('images').textContent.split('\n')
      const hashes = JSON.parse(document.getElementById('assignment').textContent).sources.flatMap(s=>s.images)
      for (const [index,data] of pages.entries()) {
        const raw = Uint8Array.from(atob(data),c=>c.charCodeAt(0))
        const hash = await crypto.subtle.digest('SHA-256',raw)
        if (Array.from(new Uint8Array(hash),x=>x.toString(16).padStart(2,'0')).join('')!==hashes[index]) return index
        const image = await createImageBitmap(new Blob([raw],{type:'image/png'}))
        if (image.width!==1224 || image.height!==1584) return index
        image.close()
      }
      return pages.length
    })
    assert.equal(inspected,500)
    const first = packet.items[0]
    assert.equal(first.table,null)
    for (let n=1;n<first.page;n++) await press('more')
    await visible('page')
    await press('choose')
    await visible('outline')
    assert.equal(await page.evaluate(()=>document.activeElement.id),'judge')
    assert.match(await get('suggestion').textContent(),new RegExp('physical page '+first.page+', printed '+first.printed))
    assert.equal(await get('quoted').textContent(),first.quote_sha256)
    assert.equal(await get('region').inputValue(),'')
    assert.equal(await get('labels').isVisible(),false)
    await fits()
    await press('toggle')
    assert.equal(await get('outline').isVisible(),false)
    await press('toggle')
    await press('prev')
    await visible('page')
    assert.equal(await get('outline').isVisible(),false)
    await press('show')
    await visible('outline')
    await press('record')
    assert.match(await get('tip').textContent(),/Choose each/)
    await get('region').selectOption('uncertain')
    await get('reason').fill('Generated test only. İ−2 & <example>')
    await press('record')
    await visible('page')
    assert.match(await get('count').textContent(),/^1 of 80/)
    assert.equal(await get('outline').isVisible(),false)
    await page.setViewportSize({width:320,height:760})
    await page.emulateMedia({colorScheme:'dark'})
    await press('absent')
    await visible('outline')
    const item = packet.items[1]
    assert.ok(item.table)
    for (const field of Object.values(item.table)) assert.ok((await get('cell').textContent()).includes(field))
    assert.equal(await get('labels').inputValue(),'')
    const bounds = await get('outline').evaluate(x=>['x','y','width','height'].map(attr=>Number(x.getAttribute(attr))))
    const [x,y,r,b] = item.box
    assert.deepEqual(bounds,[x*1224-3,y*1584-3,(r-x)*1224+6,(b-y)*1584+6])
    await page.locator('#second summary').press('Enter')
    await fits()
    await press('zoom')
    await fits()
    assert.ok(await get('surface').evaluate(x=>x.scrollWidth>x.clientWidth))
    await press('zoom')
    await get('region').selectOption('differs')
    await get('reason').fill('Synthetic table disagreement.')
    await press('record')
    assert.match(await get('count').textContent(),/^1 of 80/)
    await get('labels').selectOption('uncertain')
    await press('record')
    assert.match(await get('count').textContent(),/^2 of 80/)
    await page.locator('#storage summary').press('Enter')
    assert.ok(await get('restore').isDisabled())
    await press('save')
    assert.equal(downloads,0)
    await get('alias').fill('synthetic-b')
    const download = page.waitForEvent('download')
    await press('save')
    const bytes = fs.readFileSync(await (await download).path())
    const votes = JSON.parse(bytes)
    assert.equal(votes.packet_sha256,digest)
    assert.equal(votes.rows.length,2)
    assert.equal(votes.rows[0].first_page,first.page)
    assert.equal(votes.rows[1].first_page,0)
    assert.equal(votes.rows[1].labels,'uncertain')
    assert.ok(await get('alias').isEditable()===false)
    await ready()
    await page.locator('#storage summary').press('Enter')
    const upload = text => get('restore').setInputFiles({name:'test.json',mimeType:'application/json',buffer:Buffer.from(text)})
    const original = bytes.toString()
    for (const bad of [original.replace(digest,'unknown'),original.replace('synthetic-b','not an alias'),
      original.replace(item.case,first.case),original.replace('uncertain','invalid'),
      original.replace('0,"region"','false,"region"'),original.replace('Generated','\\u0001'),
      original.slice(0,-1)+',"rows":[]}',original.replace('page-votes/1','page-votes/2'),'['.repeat(270000)]) {
      assert.notEqual(bad,original)
      await upload(bad)
      await visible('work')
      assert.match(await get('tip').textContent(),/refused/)
      assert.match(await get('count').textContent(),/^0 of 80/)
    }
    await upload(bytes)
    await visible('work')
    assert.match(await get('tip').textContent(),/Resumed 2/)
    assert.ok(await get('restore').isDisabled())
    await press('back')
    await visible('outline')
    assert.equal(await get('labels').inputValue(),'uncertain')
    await press('back')
    await visible('outline')
    assert.equal(await get('reason').inputValue(),votes.rows[0].reason)
    await get('reason').fill('Reopening the recorded assessment')
    assert.match(await get('count').textContent(),/^1 of 80/)
    await fits()
    assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0)
    assert.deepEqual([external,errors,downloads],[0,0,1])
    await context.close()
    console.log('500 decoded pages, 80 links, mock disputes, altered worksheets, keyboard and narrow layout passed')
  } finally {
    await browser.close()
  }
}

exercise().catch(e=>{
  console.error('Synthetic page review check failed.',e.name,e.stack?.split('\n').find(s=>s.includes('page_review.cjs:'))?.split('page_review.cjs:').pop())
  process.exitCode=1
}).finally(()=>fs.rmSync(root,{recursive:true,force:true}))
