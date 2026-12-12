import { chromium } from 'playwright-core'
import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { fileURLToPath } from 'node:url'
import fs from 'node:fs/promises'
import { spawn } from 'node:child_process'
import os from 'node:os'
import path from 'node:path'
const root = fileURLToPath(new URL('../../', import.meta.url))
const data = await fs.mkdtemp(path.join(os.tmpdir(), 'caiji-test-'))
const proc = spawn(path.join(root, 'release/caiji-server'), [
  '-addr',
  '127.0.0.1:0',
  '-data',
  data,
  '-no-sync'
])
const address = await new Promise((resolve, reject) => {
  proc.stdout.on('data', (d) => {
    const m = String(d).match(/127\.0\.0\.1:\d+/)
    if (m) resolve('http://' + m[0])
  })
  proc.on('error', reject)
  proc.on('exit', () => reject(new Error('服务提前退出')))
})
const dir = path.join(root, 'tmp', 'screens')
await fs.mkdir(dir, { recursive: true })
const errors = []
const browser = await chromium.launch({
  executablePath: process.env.CHROME_PATH || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  headless: true
})
const shot = (p, n) => p.screenshot({ path: path.join(dir, n + '.png') })
const btn = (p, s) => p.getByRole('button', { name: s, exact: true }).first()
async function load(width = 1360) {
  const p = await browser.newPage({ viewport: { width, height: 900 }, acceptDownloads: true })
  p.setDefaultTimeout(7000)
  p.on('pageerror', (e) => errors.push(e.message))
  p.on('dialog', (d) => d.accept())
  await p.goto(address)
  await p.locator('.hero-balls').waitFor()
  return p
}
const secret = randomUUID()
let p
try {
  p = await load()
  assert.equal(await btn(p, '打开网页版').count(), 0, '普通网页无需重复的网页入口')
  const desktop = await browser.newPage({ viewport: { width: 1360, height: 900 } })
  desktop.setDefaultTimeout(8000)
  desktop.on('pageerror', e => errors.push(e.message))
  const shared = 'https://caiji.example.org:8443'
  await desktop.addInitScript((address) => {
    window.go = {
      main: {
        Desktop: {
          Address: async () => address,
          Call: async (method, body) =>
            (
              await fetch('/api/' + method, {
                method: 'POST',
                body,
                headers: { 'Content-Type': 'application/json', 'X-Caiji': '1' }
              })
            ).text()
        }
      }
    }
    window.runtime = {
      BrowserOpenURL: (url) => {
        window.openedAddress = url
      }
    }
  }, shared)
  await desktop.goto(address)
  await desktop.locator('.hero-balls').waitFor()
  await shot(desktop, 'desktop')
  await btn(desktop, '设置').click()
  await desktop.getByLabel('同步服务地址').fill('https://unsaved.example.org')
  await btn(desktop, '打开网页版').click()
  assert.equal(await desktop.evaluate(() => window.openedAddress), shared, '只应打开当前已连接的服务')
  await desktop.close()
  const icon = await p.evaluate(async () => {
    const img = new Image()
    img.src = '/mark.svg'
    await img.decode()
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = 1024
    canvas.getContext('2d').drawImage(img, 0, 0, 1024, 1024)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  if (process.env.BUILD_ICON)
    await fs.writeFile(path.join(root, 'build/appicon.png'), Buffer.from(icon, 'base64'))
  await shot(p, 'home')
  assert(
    await p.evaluate(
      () =>
        document.querySelector('aside').getBoundingClientRect().right <=
        document.querySelector('main').getBoundingClientRect().left
    ),
    '导航遮挡了主内容'
  )
  await btn(p, '录入彩票').click()
  await p.locator('input[type=password]').first().fill(secret)
  await p.locator('input[type=password]').last().fill(secret)
  await btn(p, '创建私人账户').click()
  await p.locator('textarea.numbers').waitFor()
  await btn(p, '关闭').click()
  const narrow = await load(800)
  assert(await narrow.evaluate(() => document.documentElement.scrollWidth <= 800), '窄窗口横向溢出')
  await narrow.close()
  const phone = await load(360)
  await shot(phone, 'phone')
  assert(await phone.evaluate(() => document.documentElement.scrollWidth <= 360), '手机页面横向溢出')
  await btn(phone, '录入彩票').click()
  await phone.locator('input[type=password]').fill(secret)
  await btn(phone, '登录').click()
  const issue = (await phone.locator('.hero h2').innerText()).match(/\d{7}/)[0]
  const balls = await phone.locator('.hero-balls .ball').allTextContents()
  await phone.locator('input[list=recent]').fill(issue)
  await phone
    .locator('textarea.numbers')
    .fill(balls.slice(0, 6).join(' ') + ' + ' + balls[6] + '\n01 05 11 13 24 31 + 09')
  await shot(phone, 'record')
  await btn(phone, '确认已购，保存到票夹').click()
  await phone.locator('.ticket .outcome').waitFor()
  await phone.getByText(/一等奖 × 1/).waitFor()
  await shot(phone, 'phone-result')
  await phone.reload()
  await btn(phone, '票夹').click()
  await phone.locator('.ticketrow').waitFor()
  await btn(p, '我的票夹').click()
  await p.locator('.ticketrow').first().waitFor({ timeout: 13000 })
  assert.equal(await p.locator('.ticketrow').count(), 1)
  await shot(p, 'wallet')
  await p.getByPlaceholder('0.00').fill('6.50')
  await btn(p, '登记实收').click()
  await p.getByText('¥6.50', { exact: true }).first().waitFor()
  await btn(p, '收支统计').click()
  assert((await p.locator('.metrics').innerText()).includes('2.50'))
  await btn(p, '全部记录').click()
  await btn(p, '编辑记录').click()
  await p.getByPlaceholder('可选').fill('跨端同步')
  await btn(p, '保存更改').click()
  await p.getByText('跨端同步', { exact: true }).waitFor()
  await phone.locator('.ticketrow').click()
  await phone.getByText('跨端同步', { exact: true }).waitFor({ timeout: 13000 })
  await btn(p, '开奖大厅').click()
  await btn(p, '大乐透').click()
  await btn(p, '历年派奖规则').click()
  await p.getByText('2022 年 · 22040 – 22068 期', { exact: true }).waitFor()
  await btn(p, '收起派奖规则').click()
  await p.getByLabel('只看派奖期').check()
  await p.getByText('共 17 期', { exact: false }).waitFor()
  await p.locator('.hist.record').first().locator('button').first().click()
  await p.getByText('大乐透派奖期', { exact: true }).waitFor()
  await btn(p, '关闭').click()
  await btn(p, '核对号码').click()
  const photo = await p.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 980
    canvas.height = 120
    const c = canvas.getContext('2d')
    c.fillStyle = 'white'
    c.fillRect(0, 0, 980, 120)
    c.fillStyle = 'black'
    c.font = 'bold 58px Arial'
    c.fillText('01  03  07  22  35  +  02  05', 25, 80)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  await p
    .locator('dialog input[type=file]')
    .setInputFiles({ name: 'numbers.png', mimeType: 'image/png', buffer: Buffer.from(photo, 'base64') })
  await p.getByText('识别原文', { exact: false }).waitFor({ timeout: 25000 })
  assert.equal(await p.locator('textarea.numbers').inputValue(), '')
  await btn(p, '放弃识别').click()
  await p.locator('textarea.numbers').fill('01 03 07 22 35 + 02 05')
  await p.locator('dialog button[type=submit]').click()
  await p.locator('dialog .outcome').waitFor()
  await p.locator('input[list=recent]').fill('26051')
  await p.locator('textarea.numbers').fill('01 02 03 04 05 + 02 11')
  await p.locator('dialog input[type=number]').fill('9')
  await p.locator('dialog button[type=submit]').click()
  await p.getByText(/含派奖合计.*126.00/).waitFor()
  await p.locator('dialog .outcome').scrollIntoViewIfNeeded()
  await p.locator('.toast').waitFor({ state: 'hidden' })
  await shot(p, 'bonus')
  await p.locator('dialog input[type=number]').fill('8')
  await p.locator('dialog button[type=submit]').click()
  await p.getByText(/单期未满门槛/).waitFor()
  await btn(p, '关闭').click()
  await btn(p, '数据分析').click()
  await p.locator('canvas').first().waitFor()
  await p.waitForTimeout(400)
  await shot(p, 'analysis')
  const [file] = await Promise.all([p.waitForEvent('download'), btn(p, 'Excel').click()])
  await file.saveAs(path.join(dir, 'analysis.xlsx'))
  await btn(p, '号码工具').click()
  await btn(p, '随机生成').click()
  await btn(p, '收藏').click()
  await p
    .locator('.toast')
    .getByText(/已加入收藏/)
    .or(p.getByText(/已加入收藏/))
    .first()
    .waitFor()
  await p.getByText('用于历史实验', { exact: false }).first().click()
  await btn(p, '运行实验').click()
  await p.getByText('历史命中分布', { exact: true }).waitFor()
  await p.waitForTimeout(350)
  await shot(p, 'research')
  await btn(p, '保存报告').click()
  await p
    .getByText(/固定号码 · /)
    .last()
    .waitFor()
  await btn(p, '设置').click()
  await p.getByText('已登录设备', { exact: true }).waitFor()
  await btn(p, '一键拉取全部历史').click()
  await btn(p, '暂停补档').click()
  await btn(p, '继续补档').waitFor()
  await p.reload()
  await btn(p, '设置').click()
  await btn(p, '继续补档').click()
  if (process.env.CAIJI_LIVE === '1') {
    // 两个客户端均离开应用，让服务独自拉取。只读请求不触发翻页。
    await btn(p, '暂停补档').waitFor()
    await Promise.all([p.goto('about:blank'), phone.goto('about:blank')])
    const until = Date.now() + 45000
    let pages = 0
    do {
      await new Promise((resolve) => setTimeout(resolve, 2000))
      const response = await p.request.post(address + '/api/status', {
        headers: { 'X-Caiji': '1' },
        data: {}
      })
      const status = await response.json()
      pages = status.backfill.filter((job) => job.Page > 0).length
    } while (pages < 2 && Date.now() < until)
    assert(pages >= 2, '关闭页面后后台补档没有推进两个彩种')
    await Promise.all([p.goto(address), phone.goto(address)])
    await btn(p, '设置').click()
    await p.locator('progress[value="1"]').first().waitFor()
    await shot(p, 'backfill')
    console.log('后台补档实测通过，两个客户端离开后进度仍在增加')
  }
  await btn(p, '暂停补档').click()
  await btn(p, '继续补档').waitFor()
  assert.equal(await p.locator('progress').count(), 5)
  await p.locator('.toast').waitFor({ state: 'hidden' })
  await shot(p, 'settings')
  const [backup] = await Promise.all([p.waitForEvent('download'), btn(p, '导出 JSON').click()])
  const content = await fs.readFile(await backup.path())
  const json = JSON.parse(content)
  assert.equal(json.items.length, 3)
  assert.equal(json.items.find((i) => i.Kind === 'ticket').Body.Receipts[0].Amount, 650)
  await p
    .locator('main input[type=file]')
    .setInputFiles({ name: 'backup.json', mimeType: 'application/json', buffer: content })
  await p.getByText(/跳过 3 条/).waitFor()
  json.items = json.items.filter((e) => e.Kind === 'ticket')
  json.items[0].ID = randomUUID()
  json.items[0].Body.Note = '备份恢复测试'
  await p.locator('main input[type=file]').setInputFiles({
    name: 'test.json',
    mimeType: 'application/json',
    buffer: Buffer.from(JSON.stringify(json))
  })
  await p.getByText(/可导入 1 条/).waitFor()
  await btn(p, '确认导入').click()
  await p.getByText(/已导入 1 条/).waitFor()
  await btn(p, '我的票夹').click()
  assert.equal(await p.locator('.ticketrow').count(), 2)
  await p.getByPlaceholder('搜索期号或备注').fill('跨端同步')
  await btn(p, '移入回收站').click()
  await btn(p, '回收站').click()
  await btn(p, '恢复').click()
  await btn(p, '全部记录').click()
  await p.getByText('跨端同步', { exact: true }).waitFor()
  await btn(p, '设置').click()
  await btn(p, '撤销').click()
  await phone.reload()
  await btn(phone, '登录查看 →').waitFor()
  await btn(p, '退出登录').click()
  await btn(p, '登录票夹').waitFor()
  assert.deepEqual(errors, [])
  console.log(
    'PASS: desktop/mobile, auth, two-client sync, ticket, prize, cash flow, edit, local OCR, charts, XLSX, favorites, worker, JSON backup, recycle, revoke and logout'
  )
} catch (e) {
  if (p) await shot(p, 'failure')
  console.log(errors)
  throw e
} finally {
  await browser.close()
  proc.kill('SIGINT')
  if (proc.exitCode === null && proc.signalCode === null)
    await new Promise((resolve) => proc.once('exit', resolve))
  await fs.rm(data, { recursive: true, force: true })
}
