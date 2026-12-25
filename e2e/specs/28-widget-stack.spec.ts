import type { Locator, Page } from '@playwright/test'
import { Api, expect, openApp, origin, test, toggleEdit } from '../helpers'

// Widget Stacking (docs/PLUGINS.md §18): drag-to-stack vs drag-to-reorder, slide switching (buttons, dots, keyboard,
// horizontal swipe without clicking inner links), lazy data loading + cache reuse, autoplay with hover/edit pause,
// Manage Stack & Join Stack modals, context menu actions, auto-dissolve when <= 1 member remains, shared layout, and
// read-only guest access. Every test starts from `api.reset()`.

interface W {
  id: string
  plugin: string
  widget: string
  workspace_id: string
  sort: number
  w: number
  h: number
  stack_id?: string
  stack_order?: number
  stack_interval?: number
}

const widgetsOf = async (api: Api): Promise<W[]> => ((await api.bootstrap()) as any).widgets as W[]
const widgetOf = async (api: Api, id: string) => (await widgetsOf(api)).find((w) => w.id === id)!
const install = (api: Api, id: string) => api.call('POST', '/api/plugins', { catalog: id, enable: true })
const add = (api: Api, plugin: string, widget: string, extra: Record<string, unknown> = {}) =>
  api.call<W>('POST', '/api/widgets', {
    plugin,
    widget,
    workspace_id: '',
    config: plugin === 'countdown' ? { label: 'Event', date: '2099-01-01' } : {},
    ...extra,
  })
const stackWidgets = (api: Api, source_id: string, target_id: string) =>
  api.call<{ stack_id: string; widgets: W[] }>('POST', '/api/widgets/stack', { source_id, target_id })

const card = (page: Page, id: string) => page.locator(`[data-testid="widget"][data-widget-id="${id}"]`)
const stackCell = (page: Page, stackId?: string) =>
  stackId ? page.locator(`[data-testid="widget-stack"][data-stack-id="${stackId}"]`) : page.getByTestId('widget-stack')
const cellOf = (page: Page, wid: string) => page.locator(`.wgi[data-wid="${wid}"]`)

/** Wait until visible widget data finishes loading and grid positions stop moving. */
async function settled(page: Page) {
  await expect(page.locator('[data-testid="widget"][aria-busy="true"]')).toHaveCount(0)
  await expect(page.getByTestId('widget-skeleton')).toHaveCount(0)
  let prev = ''
  await expect
    .poll(async () => {
      const now = JSON.stringify(
        await page.locator('.wgi').evaluateAll((els) =>
          els.map((e) => {
            const r = e.getBoundingClientRect()
            return [r.x, r.y, r.width, r.height].map(Math.round)
          }),
        ),
      )
      const same = now === prev
      prev = now
      return same
    })
    .toBe(true)
}

/** Drag `from` onto either the center (stack) or outer edge (reorder) of `to`. */
async function dragToTarget(page: Page, from: Locator, to: Locator, zone: 'center' | 'before' | 'after') {
  const a = (await from.boundingBox())!
  const b = (await to.boundingBox())!
  const sx = a.x + a.width / 2
  const sy = a.y + a.height / 2
  const tx = zone === 'center' ? b.x + b.width * 0.5 : zone === 'before' ? b.x + b.width * 0.1 : b.x + b.width * 0.9
  const ty = b.y + b.height * 0.5
  await page.mouse.move(sx, sy)
  await page.mouse.down()
  await page.mouse.move(sx + 10, sy + 10, { steps: 3 })
  for (let i = 1; i <= 8; i++) {
    await page.mouse.move(sx + ((tx - sx) * i) / 8, sy + ((ty - sy) * i) / 8)
    await page.waitForTimeout(40)
  }
  await page.waitForTimeout(260)
  await page.mouse.move(tx + 1, ty + 1)
  await page.waitForTimeout(260)
}

/** Press on `from` and glide to (x, y) without ever resting on the way, however long that takes. */
async function glide(page: Page, from: Locator, x: number, y: number) {
  const a = (await from.boundingBox())!
  const sx = a.x + a.width / 2
  const sy = a.y + a.height / 2
  await page.mouse.move(sx, sy)
  await page.mouse.down()
  const n = Math.ceil(Math.hypot(x - sx, y - sy) / 12)
  for (let i = 1; i <= n; i++) {
    await page.mouse.move(sx + ((x - sx) * i) / n, sy + ((y - sy) * i) / n)
    await page.waitForTimeout(16)
  }
}

const boxOf = async (l: Locator) => {
  const b = (await l.boundingBox())!
  return { x: b.x, y: b.y, width: Math.round(b.width), height: Math.round(b.height) }
}
const snap = (h: number) => Math.min(1200, Math.max(80, Math.round(h / 8) * 8))
const domOrder = (page: Page) => page.getByTestId('widget').evaluateAll((els) => els.map((e) => e.getAttribute('data-widget-id')!))

/** Right-click a widget or stack and click a context menu item (retries if a layout/bootstrap shift closes the menu). */
async function ctxPick(page: Page, target: Locator, item: string) {
  await expect(async () => {
    await target.click({ button: 'right', position: { x: 30, y: 20 }, timeout: 2000 })
    await expect(page.getByTestId(item)).toBeVisible({ timeout: 1500 })
    await page.getByTestId(item).click({ timeout: 2000 })
  }).toPass({ timeout: 10_000 })
}

test.describe('widget stacking', () => {
  test.afterAll(async ({ admin }) => {
    await new Api(admin).reset()
  })

  test('drag onto center creates a persistent stack; drag onto outer edge reorders without stacking', async ({ page, api }) => {
    await install(api, 'countdown')
    const a = await add(api, 'countdown', 'timer', { config: { label: 'Alpha', date: '2099-01-01' } })
    const b = await add(api, 'countdown', 'timer', { config: { label: 'Beta', date: '2099-02-02' } })

    await page.setViewportSize({ width: 1280, height: 900 })
    await openApp(page)
    await toggleEdit(page)
    await settled(page)

    // Outer edge drag reorders without showing stack highlight or stacking.
    await dragToTarget(page, page.getByTestId(`widget-grip-${b.id}`), card(page, a.id), 'before')
    await expect(cellOf(page, a.id)).not.toHaveAttribute('data-stack-target', '1')
    await page.mouse.up()
    await settled(page)
    await expect(stackCell(page)).toHaveCount(0)
    await expect
      .poll(() => page.getByTestId('widget').evaluateAll((els) => els.map((e) => e.getAttribute('data-widget-id')!)))
      .toEqual([b.id, a.id])

    // Center 50% drag highlights target and merges into a stack.
    await dragToTarget(page, page.getByTestId(`widget-grip-${a.id}`), card(page, b.id), 'center')
    await expect(cellOf(page, b.id)).toHaveAttribute('data-stack-target', '1')
    await page.mouse.up()

    const stack = stackCell(page)
    await expect(stack).toHaveCount(1)
    await expect(stack).toHaveAttribute('data-count', '2')
    await expect(stack).toHaveAttribute('data-wid', b.id)
    await expect(stack).toHaveAttribute('role', 'region')
    await expect(stack).toHaveAttribute('aria-roledescription', 'carousel')
    await expect(cellOf(page, b.id)).not.toHaveAttribute('data-stack-target', '1')

    await expect.poll(async () => {
      const ws = await widgetsOf(api)
      const sa = ws.find((x) => x.id === a.id)!
      const sb = ws.find((x) => x.id === b.id)!
      return Boolean(sa.stack_id && sa.stack_id === sb.stack_id && (sb.stack_order ?? 0) === 0 && sa.stack_order === 1)
    }).toBe(true)

    // Persists across reload.
    await page.reload()
    await settled(page)
    await expect(stackCell(page)).toHaveCount(1)
    await expect(stackCell(page)).toHaveAttribute('data-count', '2')
    await expect(stackCell(page)).toHaveAttribute('data-wid', b.id)
  })

  test('switch slides via dots, keyboard arrows and horizontal swipe without triggering inner links', async ({ page, api }) => {
    await api.call('POST', '/api/plugins', {
      source: `export const manifest = { id: "e2e-link-slide", name: "Link Slide", version: "1.0.0", widgets: [{ id: "card", name: "Link Card", size: "m", refresh: 300 }] };
export async function widget() {
  return { title: "Link Card", body: [{ type: "list", items: [{ title: "Example Target", url: "https://example.com/" }] }] };
}`,
      enable: true,
    })
    await install(api, 'world-clock')
    await install(api, 'countdown')

    const w0 = await add(api, 'e2e-link-slide', 'card', { config: {} })
    const w1 = await add(api, 'world-clock', 'clock')
    const w2 = await add(api, 'countdown', 'timer', { config: { label: 'Third', date: '2099-03-03' } })
    await stackWidgets(api, w1.id, w0.id)
    const { stack_id: stackId } = await stackWidgets(api, w2.id, w0.id)

    await openApp(page)
    await settled(page)

    const stack = stackCell(page, stackId)
    await expect(stack).toHaveAttribute('data-count', '3')
    await expect(stack).toHaveAttribute('data-index', '0')

    const slides = stack.locator('.wg-stack-slide')
    await expect(slides).toHaveCount(3)
    await expect(slides.nth(0)).toHaveAttribute('data-active', '1')
    await expect(slides.nth(1)).toHaveAttribute('aria-hidden', 'true')
    await expect(slides.nth(2)).toHaveAttribute('aria-hidden', 'true')

    const dots = stack.getByTestId('widget-stack-dots').getByTestId('widget-stack-dot')
    await expect(dots).toHaveCount(3)
    await expect(dots.nth(0)).toHaveAttribute('aria-current', 'true')

    // Dots navigation (no side arrow buttons).
    await expect(stack.locator('.wg-stack-nav')).toHaveCount(0)
    await dots.nth(1).click()
    await expect(stack).toHaveAttribute('data-index', '1')
    await expect(dots.nth(1)).toHaveAttribute('aria-current', 'true')
    await expect(slides.nth(1)).toHaveAttribute('data-active', '1')
    await expect(slides.nth(0)).toHaveAttribute('aria-hidden', 'true')

    await dots.nth(2).click()
    await expect(stack).toHaveAttribute('data-index', '2')
    await expect(dots.nth(2)).toHaveAttribute('aria-current', 'true')

    // Keyboard ArrowLeft / ArrowRight.
    await stack.focus()
    await page.keyboard.press('ArrowLeft')
    await expect(stack).toHaveAttribute('data-index', '1')
    await page.keyboard.press('ArrowRight')
    await expect(stack).toHaveAttribute('data-index', '2')

    // Return to slide 0 (with a link) and perform a horizontal swipe starting on the link itself.
    await dots.nth(0).click()
    await expect(stack).toHaveAttribute('data-index', '0')
    const linkEl = slides.nth(0).locator('a').first()
    await expect(linkEl).toBeVisible()
    // Wait for slide transition to finish so the link's hit box is inside the stack viewport.
    await expect
      .poll(async () => {
        const sb0 = await stack.boundingBox()
        const lb0 = await linkEl.boundingBox()
        return !!sb0 && !!lb0 && lb0.x >= sb0.x && lb0.x + lb0.width <= sb0.x + sb0.width + 1
      })
      .toBe(true)
    const lb = (await linkEl.boundingBox())!
    const sx = lb.x + lb.width * 0.75
    const sy = lb.y + lb.height / 2
    await page.mouse.move(sx, sy)
    await page.mouse.down()
    await page.mouse.move(sx - 120, sy + 2, { steps: 10 })
    await page.mouse.up()

    await expect(stack).toHaveAttribute('data-index', '1')
    expect(page.context().pages()).toHaveLength(1)
    expect(new URL(page.url()).pathname).toBe('/')

    // Swipe right-wards back to slide 0.
    const sb = (await stack.boundingBox())!
    await page.mouse.move(sb.x + sb.width * 0.25, sb.y + sb.height * 0.5)
    await page.mouse.down()
    await page.mouse.move(sb.x + sb.width * 0.75, sb.y + sb.height * 0.5, { steps: 10 })
    await page.mouse.up()
    await expect(stack).toHaveAttribute('data-index', '0')
  })

  test('lazy loads hidden slides only when shown and reuses cached views on revisit', async ({ page, api }) => {
    await install(api, 'world-clock')
    await install(api, 'countdown')
    await install(api, 'note')

    const w1 = await add(api, 'world-clock', 'clock')
    const w2 = await add(api, 'countdown', 'timer', { config: { label: 'Second', date: '2099-05-05' } })
    const w3 = await add(api, 'note', 'note', { config: { tone: 'yellow' } })
    await stackWidgets(api, w2.id, w1.id)
    const { stack_id: stackId } = await stackWidgets(api, w3.id, w1.id)

    const dataRequests: string[] = []
    page.on('request', (req) => {
      const m = req.url().match(/\/api\/widgets\/([^/?]+)\/data/)
      if (m && req.method() === 'GET') dataRequests.push(m[1])
    })

    await openApp(page)
    await settled(page)

    // Only the initial active slide should have requested /data.
    expect(dataRequests).toContain(w1.id)
    expect(dataRequests).not.toContain(w2.id)
    expect(dataRequests).not.toContain(w3.id)

    // Switching to slide 2 triggers its first load; slide 3 remains unloaded.
    const stack = stackCell(page, stackId)
    const dots = stack.getByTestId('widget-stack-dots').getByTestId('widget-stack-dot')
    await dots.nth(1).click()
    await expect(stack).toHaveAttribute('data-index', '1')
    await expect.poll(() => dataRequests.includes(w2.id)).toBe(true)
    await settled(page)
    expect(dataRequests).not.toContain(w3.id)

    // Returning to slide 1 reuses the cached view without skeleton flash or extra /data request.
    const w1CountBefore = dataRequests.filter((id) => id === w1.id).length
    await dots.nth(0).click()
    await expect(stack).toHaveAttribute('data-index', '0')
    await expect(card(page, w1.id).getByTestId('widget-skeleton')).toHaveCount(0)
    await expect(card(page, w1.id).getByTestId('widget-title')).toBeVisible()
    await page.waitForTimeout(150)
    expect(dataRequests.filter((id) => id === w1.id)).toHaveLength(w1CountBefore)
  })

  test('autoplay interval configures via modal, advances slides, and pauses on hover and edit mode', async ({ page, api }) => {
    await install(api, 'countdown')
    await install(api, 'world-clock')
    const w1 = await add(api, 'countdown', 'timer', { config: { label: 'Slide A', date: '2099-01-01' } })
    const w2 = await add(api, 'world-clock', 'clock')
    const { stack_id: stackId } = await stackWidgets(api, w2.id, w1.id)

    await openApp(page)
    await settled(page)
    const stack = stackCell(page, stackId)

    // Configure via Manage Stack modal (options: 0, 5, 10, 15, 30, 60).
    await ctxPick(page, stack, 'ctx-widget-stack-manage')
    const modal = page.getByTestId('widget-stack-modal')
    await expect(modal).toBeVisible()
    const ivSelect = modal.getByTestId('widget-stack-interval')
    await ivSelect.selectOption('5')
    await expect.poll(async () => (await widgetOf(api, w1.id)).stack_interval ?? 0).toBe(5)
    await expect(stack).toHaveAttribute('data-interval', '5')
    await modal.getByTestId('widget-stack-close').click()
    await expect(modal).toHaveCount(0)

    // Use minimum 3s interval for fast deterministic autoplay verification.
    await api.call('PATCH', `/api/widgets/stacks/${stackId}`, { interval: 3 })
    await page.reload()
    await settled(page)
    await page.mouse.move(10, 10)
    await expect(stack).toHaveAttribute('data-interval', '3')
    await expect(stack).toHaveAttribute('data-index', '0')

    // Advances automatically after ~3s.
    await expect(stack).toHaveAttribute('data-index', '1', { timeout: 6000 })

    // Hovering pauses autoplay.
    await stack.hover()
    const hoverIdx = (await stack.getAttribute('data-index'))!
    await page.waitForTimeout(3600)
    await expect(stack).toHaveAttribute('data-index', hoverIdx)

    // Edit mode pauses autoplay even when pointer is away.
    await page.mouse.move(10, 10)
    await toggleEdit(page, true)
    const editIdx = (await stack.getAttribute('data-index'))!
    await page.waitForTimeout(3600)
    await expect(stack).toHaveAttribute('data-index', editIdx)
  })

  test('stack management modal and context menu: join, reorder, unstack, auto-dissolve on delete, and dissolve', async ({ page, api }) => {
    await install(api, 'countdown')
    const w1 = await add(api, 'countdown', 'timer', { config: { label: 'One', date: '2099-01-01' } })
    const w2 = await add(api, 'countdown', 'timer', { config: { label: 'Two', date: '2099-02-02' } })
    const w3 = await add(api, 'countdown', 'timer', { config: { label: 'Three', date: '2099-03-03' } })
    const { stack_id: stackId } = await stackWidgets(api, w2.id, w1.id)

    await openApp(page)
    await settled(page)

    // Join 3rd standalone widget via context menu -> widget-stack-join-modal.
    await ctxPick(page, card(page, w3.id), 'ctx-widget-stack-join')
    const joinModal = page.getByTestId('widget-stack-join-modal')
    await expect(joinModal).toBeVisible()
    await joinModal.getByTestId(`widget-stack-join-${w1.id}`).click()
    await expect(joinModal).toHaveCount(0)

    const stack = stackCell(page, stackId)
    await expect(stack).toHaveAttribute('data-count', '3')

    // Reorder & unstack via Manage Stack modal.
    await ctxPick(page, stack, 'ctx-widget-stack-manage')
    const modal = page.getByTestId('widget-stack-modal')
    await expect(modal).toBeVisible()
    for (const id of [w1.id, w2.id, w3.id]) await expect(modal.getByTestId(`widget-stack-item-${id}`)).toBeVisible()

    await modal.getByTestId(`widget-stack-down-${w1.id}`).click()
    await expect.poll(async () => {
      const ws = (await widgetsOf(api)).filter((w) => w.stack_id === stackId).sort((a, b) => (a.stack_order ?? 0) - (b.stack_order ?? 0))
      return ws.map((w) => w.id)
    }).toEqual([w2.id, w1.id, w3.id])

    await modal.getByTestId(`widget-stack-up-${w3.id}`).click()
    await expect.poll(async () => {
      const ws = (await widgetsOf(api)).filter((w) => w.stack_id === stackId).sort((a, b) => (a.stack_order ?? 0) - (b.stack_order ?? 0))
      return ws.map((w) => w.id)
    }).toEqual([w2.id, w3.id, w1.id])

    await modal.getByTestId(`widget-stack-unstack-${w3.id}`).click()
    await expect(modal.getByTestId(`widget-stack-item-${w3.id}`)).toHaveCount(0)
    await modal.getByTestId('widget-stack-close').click()
    await expect(modal).toHaveCount(0)

    await expect(stack).toHaveAttribute('data-count', '2')
    await expect.poll(async () => (await widgetOf(api, w3.id)).stack_id || '').toBe('')

    // Delete active slide in edit mode when 2 remain -> auto-dissolves into standalone widget.
    await toggleEdit(page, true)
    await settled(page)
    await expect(stack.getByTestId(`widget-stack-manage-${stackId}`)).toBeVisible()
    await stack.getByTestId(`widget-delete-${w2.id}`).click()
    await expect(page.getByTestId('confirm-modal')).toBeVisible()
    await page.getByTestId('confirm-ok').click()

    await expect(stackCell(page)).toHaveCount(0)
    await expect(card(page, w1.id)).toBeVisible()
    await expect(card(page, w3.id)).toBeVisible()
    await expect.poll(async () => (await widgetOf(api, w1.id)).stack_id || '').toBe('')

    // Stack w1 + w3, then test Dissolve via Manage Stack modal.
    const s2 = await stackWidgets(api, w3.id, w1.id)
    await page.reload()
    await settled(page)
    await toggleEdit(page, true)
    await stackCell(page, s2.stack_id).getByTestId(`widget-stack-manage-${s2.stack_id}`).click()
    await expect(page.getByTestId('widget-stack-modal')).toBeVisible()
    await page.getByTestId('widget-stack-dissolve').click()
    await expect(page.getByTestId('widget-stack-modal')).toHaveCount(0)
    await expect(stackCell(page)).toHaveCount(0)
    await expect(page.getByTestId('widget')).toHaveCount(2)
    await expect.poll(async () => (await widgetsOf(api)).every((w) => !w.stack_id)).toBe(true)

    // Stack again, test ctx-widget-stack-remove when 2 remain (auto-dissolves) and ctx-widget-stack-dissolve.
    const s3 = await stackWidgets(api, w3.id, w1.id)
    await toggleEdit(page, false)
    await page.reload()
    await settled(page)
    await ctxPick(page, stackCell(page, s3.stack_id), 'ctx-widget-stack-remove')
    await expect(stackCell(page)).toHaveCount(0)
    await expect.poll(async () => (await widgetsOf(api)).every((w) => !w.stack_id)).toBe(true)

    const s4 = await stackWidgets(api, w3.id, w1.id)
    await page.reload()
    await settled(page)
    await ctxPick(page, stackCell(page, s4.stack_id), 'ctx-widget-stack-dissolve')
    await expect(stackCell(page)).toHaveCount(0)
    await expect.poll(async () => (await widgetsOf(api)).every((w) => !w.stack_id)).toBe(true)
  })

  test('resizing a stack syncs w/h across all members; guest switches slides read-only without edit controls', async ({ page, api, browser }) => {
    await install(api, 'countdown')
    await install(api, 'world-clock')
    const w1 = await add(api, 'countdown', 'timer', { config: { label: 'Primary', date: '2099-01-01' } })
    const w2 = await add(api, 'world-clock', 'clock')
    const { stack_id: stackId } = await stackWidgets(api, w2.id, w1.id)

    await openApp(page)
    await toggleEdit(page, true)
    await settled(page)

    const stack = stackCell(page, stackId)
    await expect(stack.getByTestId(`widget-edit-${w1.id}`)).toBeVisible()
    await expect(stack.getByTestId(`widget-more-${w1.id}`)).toBeVisible()
    await expect(stack.getByTestId(`widget-delete-${w1.id}`)).toBeVisible()
    await expect(stack.getByTestId(`widget-grip-${w1.id}`)).toBeVisible()
    await expect(stack.getByTestId(`widget-stack-manage-${stackId}`)).toBeVisible()

    const handle = stack.getByTestId(`widget-resize-${stackId}`)
    await expect(handle).toBeVisible()
    await handle.focus()
    await page.keyboard.press('ArrowRight') // 2 -> 3 columns
    await page.keyboard.press('ArrowDown') // fixed height >= 80px

    await expect.poll(async () => {
      const ws = await widgetsOf(api)
      const m1 = ws.find((w) => w.id === w1.id)!
      const m2 = ws.find((w) => w.id === w2.id)!
      return m1.w === 3 && m2.w === 3 && m1.h >= 80 && m1.h === m2.h
    }).toBe(true)
    await expect(stack).toHaveAttribute('data-w', '3')

    // Guest access: read-only slide switching, no edit/manage/resize controls.
    await api.settings({ guest_access: true })
    const gctx = await browser.newContext({ baseURL: origin(), locale: 'en-US' })
    const guest = await gctx.newPage()
    await guest.goto('/')
    await settled(guest)

    const gStack = stackCell(guest, stackId)
    await expect(gStack).toBeVisible()
    await expect(guest.getByTestId('edit-toggle')).toHaveCount(0)
    await expect(guest.getByTestId(`widget-stack-manage-${stackId}`)).toHaveCount(0)
    await expect(guest.getByTestId(`widget-resize-${stackId}`)).toHaveCount(0)

    const gDots = gStack.getByTestId('widget-stack-dots').getByTestId('widget-stack-dot')
    await gDots.nth(1).click()
    await expect(gStack).toHaveAttribute('data-index', '1')
    await gDots.nth(0).click()
    await expect(gStack).toHaveAttribute('data-index', '0')

    // Guest context menu excludes all admin stack & edit actions.
    await gStack.click({ button: 'right', position: { x: 30, y: 20 } })
    const gm = guest.getByTestId('ctx-menu-widget')
    await expect(gm).toBeVisible()
    for (const id of [
      'ctx-widget-stack-join',
      'ctx-widget-stack-manage',
      'ctx-widget-stack-remove',
      'ctx-widget-stack-dissolve',
      'ctx-widget-config',
      'ctx-widget-delete',
    ]) {
      await expect(gm.getByTestId(id)).toHaveCount(0)
    }
    await expect(gm.getByTestId('ctx-widget-refresh')).toBeVisible()
    await guest.keyboard.press('Escape')
    await gctx.close()
  })

  // [source, target]: plugin kind + size; 0 = default width / automatic height
  type Spec = { clock?: boolean; w?: number; h?: number }
  const cases: [string, Spec, Spec, number][] = [
    ['small onto large, both default', {}, { clock: true }, 4],
    ['large onto small, both default', { clock: true }, {}, 2],
    ['short onto tall', { w: 3, h: 96 }, { w: 3, h: 400 }, 3],
    ['tall onto short', { w: 3, h: 400 }, { w: 3, h: 96 }, 3],
    ['full width onto narrow', { clock: true, w: 6, h: 240 }, { w: 1 }, 1],
    ['narrow onto full width', { w: 1 }, { clock: true, w: 6 }, 6],
  ]
  for (const [name, src, tgt, wantW] of cases) {
    test(`different sizes: ${name} takes the target's size for good`, async ({ page, api }) => {
      await install(api, 'countdown')
      await install(api, 'world-clock')
      const mk = (o: Spec) => add(api, o.clock ? 'world-clock' : 'countdown', o.clock ? 'clock' : 'timer', { w: o.w ?? 0, h: o.h ?? 0 })
      const a = await mk(src)
      const b = await mk(tgt)
      await page.setViewportSize({ width: 1280, height: 1000 })
      await openApp(page)
      await toggleEdit(page)
      await settled(page)

      const before = await boxOf(card(page, b.id))
      const wantH = tgt.h || snap(before.height)
      await glide(page, page.getByTestId(`widget-grip-${a.id}`), before.x + before.width / 2, before.y + before.height / 2)
      await expect(cellOf(page, b.id)).toHaveAttribute('data-stack-target', '1')
      // the target did not run away: it is still centered under the pointer
      const at = (await card(page, b.id).boundingBox())!
      expect(Math.abs(at.x + at.width / 2 - before.x - before.width / 2)).toBeLessThan(2)
      expect(Math.abs(at.y + at.height / 2 - before.y - before.height / 2)).toBeLessThan(2)
      await page.mouse.up()

      const stack = stackCell(page)
      await expect(stack).toHaveAttribute('data-count', '2')
      const sizes = async () => (await widgetsOf(api)).map((w) => [w.w, w.h])
      await expect.poll(sizes).toEqual([[wantW, wantH], [wantW, wantH]])

      // every slide leaves the card exactly as it is, during the transition as well
      await toggleEdit(page, false)
      await settled(page)
      const box0 = await boxOf(stack.locator('.wg-stack'))
      expect([box0.width, box0.height]).toEqual([before.width, wantH])
      const dots = stack.getByTestId('widget-stack-dot')
      for (const k of [1, 0, 1]) {
        await dots.nth(k).click()
        await expect(stack).toHaveAttribute('data-index', String(k))
        expect(await boxOf(stack.locator('.wg-stack'))).toEqual(box0)
        await settled(page)
        expect(await boxOf(stack.locator('.wg-stack'))).toEqual(box0)
      }

      await ctxPick(page, stack, 'ctx-widget-stack-dissolve')
      await expect(stackCell(page)).toHaveCount(0)
      await expect.poll(sizes).toEqual([[wantW, wantH], [wantW, wantH]])
      await page.reload()
      await settled(page)
      for (const id of [a.id, b.id]) {
        const c = await boxOf(card(page, id))
        expect([c.width, c.height]).toEqual([before.width, wantH])
      }
    })
  }

  test('a card dropped onto a stack, and a stack onto a card, take the size of the target; a removed member keeps it', async ({ page, api }) => {
    await install(api, 'countdown')
    await install(api, 'world-clock')
    const a = await add(api, 'countdown', 'timer', { w: 2, h: 160 })
    const b = await add(api, 'countdown', 'timer')
    const c = await add(api, 'world-clock', 'clock', { w: 4, h: 320 })
    const d = await add(api, 'world-clock', 'clock', { w: 3, h: 200 })
    await stackWidgets(api, b.id, a.id)
    await page.setViewportSize({ width: 1280, height: 1000 })
    await openApp(page)
    await toggleEdit(page)
    await settled(page)
    const sizes = async () => Object.fromEntries((await widgetsOf(api)).map((w) => [w.id, `${w.w}x${w.h}`]))
    const drop = async (grip: string, target: Locator) => {
      const t = (await target.boundingBox())!
      await glide(page, page.getByTestId(`widget-grip-${grip}`), t.x + t.width / 2, t.y + t.height / 2)
      await page.mouse.up()
      await settled(page)
    }

    // card -> stack
    await drop(c.id, stackCell(page).locator('.wg-stack'))
    await expect(stackCell(page)).toHaveAttribute('data-count', '3')
    await expect.poll(sizes).toEqual({ [a.id]: '2x160', [b.id]: '2x160', [c.id]: '2x160', [d.id]: '3x200' })
    // stack -> card
    await drop(a.id, card(page, d.id))
    await expect(stackCell(page)).toHaveAttribute('data-count', '4')
    const all = { [a.id]: '3x200', [b.id]: '3x200', [c.id]: '3x200', [d.id]: '3x200' }
    await expect.poll(sizes).toEqual(all)

    // reorder + remove in the Manage Stack modal
    const sid = (await widgetOf(api, d.id)).stack_id!
    await page.getByTestId(`widget-stack-manage-${sid}`).click()
    await page.getByTestId(`widget-stack-down-${d.id}`).click()
    await expect.poll(async () => (await widgetOf(api, a.id)).stack_order ?? 0).toBe(0)
    await page.getByTestId(`widget-stack-unstack-${c.id}`).click()
    await page.getByTestId('widget-stack-close').click()
    await expect(stackCell(page)).toHaveAttribute('data-count', '3')
    expect(await sizes()).toEqual(all)
    await settled(page)
    expect((await boxOf(card(page, c.id))).height).toBe(200)
  })

  test('Join Stack modal locks the rendered height of the target; taller content scrolls inside the slide', async ({ page, api }) => {
    await install(api, 'countdown')
    await install(api, 'world-clock')
    const a = await add(api, 'world-clock', 'clock', { w: 6, config: { zones: 'UTC, Asia/Tokyo, Asia/Shanghai, Europe/Berlin, Europe/London, America/New_York, America/Chicago, Australia/Sydney' } })
    const b = await add(api, 'countdown', 'timer')
    await openApp(page)
    await settled(page)
    const before = await boxOf(card(page, b.id))
    await ctxPick(page, card(page, a.id), 'ctx-widget-stack-join')
    await page.getByTestId(`widget-stack-join-${b.id}`).click()
    await expect(stackCell(page)).toHaveAttribute('data-count', '2')
    const want = [2, snap(before.height)]
    await expect.poll(async () => (await widgetsOf(api)).map((w) => [w.w, w.h])).toEqual([want, want])

    await stackCell(page).getByTestId('widget-stack-dot').nth(1).click()
    await settled(page)
    const body = card(page, a.id).locator('.wg-body')
    const m = await body.evaluate((el) => {
      el.scrollTop = 40
      return { over: el.scrollHeight - el.clientHeight, top: el.scrollTop, bottom: el.getBoundingClientRect().bottom, card: el.closest('.wg-stack')!.getBoundingClientRect().bottom }
    })
    expect(m.over).toBeGreaterThan(20)
    expect(m.top).toBeGreaterThan(0)
    expect(m.bottom).toBeLessThan(m.card)
  })

  test('outer edge: passing through keeps the layout, resting previews the new order, a quick drop still sorts', async ({ page, api }) => {
    await install(api, 'countdown')
    await install(api, 'world-clock')
    const a = await add(api, 'countdown', 'timer')
    const b = await add(api, 'world-clock', 'clock')
    await openApp(page)
    await toggleEdit(page)
    await settled(page)
    const placed = () => page.locator('.wgi[data-wid]').evaluateAll((els) => els.sort((x, y) => Number((x as HTMLElement).style.order) - Number((y as HTMLElement).style.order)).map((e) => (e as HTMLElement).dataset.wid))

    const t = await boxOf(card(page, b.id))
    await glide(page, page.getByTestId(`widget-grip-${a.id}`), t.x + t.width * 0.88, t.y + t.height * 0.5)
    expect(await placed()).toEqual([a.id, b.id])
    // resting on the far edge moves the cards, and what slides under the pointer is not taken for a stack target
    await expect.poll(placed).toEqual([b.id, a.id])
    await page.waitForTimeout(400)
    await expect(page.locator('.wgi[data-stack-target]')).toHaveCount(0)
    expect(await placed()).toEqual([b.id, a.id])
    await page.keyboard.press('Escape')
    await page.mouse.up()
    expect(await domOrder(page)).toEqual([a.id, b.id])

    // no rest at all: the drop takes the place under the pointer
    await settled(page)
    await glide(page, page.getByTestId(`widget-grip-${a.id}`), t.x + t.width * 0.88, t.y + t.height * 0.5)
    await page.mouse.up()
    await expect.poll(() => domOrder(page)).toEqual([b.id, a.id])
    await expect.poll(async () => (await widgetsOf(api)).sort((x, y) => x.sort - y.sort).map((w) => w.id)).toEqual([b.id, a.id])
    await expect(stackCell(page)).toHaveCount(0)
  })
})
