import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks'
import { openCtx } from './ContextMenu'
import { Icon } from './icons'
import { loc, t } from './i18n'
import { Modal } from './parts'
import { closeModal, curWs, editMode, isAdmin, modal, plugins, widgets } from './store'
import type { PluginInfo, PluginWidgetDef, WidgetInstance, WidgetView } from './types'
import { wIcon } from './WidgetBlocks'
import {
  askDelete,
  beginReorder,
  beginResize,
  cellVars,
  effW,
  getCachedView,
  groupWidgetUnits,
  moveBy,
  patchStack,
  resizeKey,
  stackTotalCount,
  stackWidgets,
  unitKey,
  useRows,
  useWidgetData,
  widgetMenu,
  WidgetSlideSection,
  type DataMode,
  type GridUnit,
  type SlideMeta,
} from './Widgets'

export interface StackProps {
  stackId: string
  lead: WidgetInstance
  items: WidgetInstance[]
  edit: boolean
  order: string[]
  units: GridUnit[]
}

const SWIPE_SKIP = 'input,textarea,select,button,iframe,[data-sort="1"],.wg-stack-nav,.wg-stack-dots,.wg-actions,.wg-resize'
const INTERVAL_OPTS = [0, 5, 10, 15, 30, 60]

function StackSlide({
  inst,
  p,
  def,
  edit,
  mode,
  isActive,
  visible,
  anim,
  slideStyle,
  leadId,
  order,
  units,
  onMeta,
  onTone,
}: {
  inst: WidgetInstance
  p?: PluginInfo
  def?: PluginWidgetDef
  edit: boolean
  mode: DataMode
  isActive: boolean
  visible: boolean
  anim: boolean
  slideStyle?: Record<string, string | number>
  leadId: string
  order: string[]
  units: GridUnit[]
  onMeta: (id: string, meta: SlideMeta) => void
  onTone: (tone: WidgetView['tone'] | undefined) => void
}) {
  const active = !!p?.enabled && !!def
  const data = useWidgetData(inst, def?.refresh || 300, active, mode)
  const tone = data.st.view?.tone && ['yellow', 'pink', 'blue', 'green', 'purple'].includes(data.st.view.tone) ? data.st.view.tone : undefined
  useEffect(() => {
    if (isActive) onTone(tone)
  }, [isActive, tone])

  return (
    <div
      class={'wg-stack-slide' + (anim ? ' anim' : '')}
      data-active={isActive ? '1' : undefined}
      data-vis={visible ? '1' : undefined}
      aria-hidden={isActive ? undefined : 'true'}
      inert={!isActive || undefined}
      style={slideStyle}
    >
      <WidgetSlideSection
        inst={inst}
        p={p}
        def={def}
        edit={edit}
        data={data}
        inStack
        onMeta={(meta) => onMeta(inst.id, meta)}
        onGripKey={(d) => moveBy(leadId, d, order, units, 'widget-grip-' + inst.id)}
      />
    </div>
  )
}

export function WidgetStack({ stackId, lead, items, edit, order, units }: StackProps) {
  const ps = plugins.value
  const admin = isAdmin.value
  const n = items.length
  const [idx, setIdx] = useState(0)
  const activeIdx = n ? Math.min(idx, n - 1) : 0
  useEffect(() => {
    if (n && idx >= n) setIdx(n - 1)
  }, [n, idx])

  const cell = useRef<HTMLDivElement>(null)
  const cardRef = useRef<HTMLElement>(null)
  const vpRef = useRef<HTMLDivElement>(null)
  const metaRef = useRef<Record<string, SlideMeta>>({})
  const swipeCleanupRef = useRef<(() => void) | null>(null)
  const goTimer = useRef(0)

  const [swiping, setSwiping] = useState(false)
  const [dragDx, setDragDx] = useState(0)
  const [trans, setTrans] = useState<{ from: number; dir: 1 | -1; fromDx: number; phase: 'prep' | 'run' } | null>(null)
  const [hovered, setHovered] = useState(false)
  const [focusedInput, setFocusedInput] = useState(false)
  const [docHidden, setDocHidden] = useState(() => typeof document !== 'undefined' && document.hidden)
  const [activeTone, setActiveTone] = useState<WidgetView['tone'] | undefined>(undefined)

  useRows(cell)

  useEffect(() => {
    const onVis = () => setDocHidden(document.hidden)
    document.addEventListener('visibilitychange', onVis)
    return () => {
      document.removeEventListener('visibilitychange', onVis)
      swipeCleanupRef.current?.()
      clearTimeout(goTimer.current)
    }
  }, [])

  const activeInst = items[activeIdx] || lead
  const leadP = ps.find((x) => x.id === lead.plugin)
  const leadDef = leadP?.widgets?.find((d) => d.id === lead.widget)
  const leadSize = leadDef?.size || 'm'
  const w = effW(lead.w, leadSize)
  const fixed = !!lead.h && lead.h > 0
  const interval = lead.stack_interval || 0

  const go = (nextIdx: number, dir: 1 | -1, fromDx = 0) => {
    if (n < 2 || nextIdx === activeIdx) return
    clearTimeout(goTimer.current)
    const prev = activeIdx
    setIdx(nextIdx)
    setTrans({ from: prev, dir, fromDx, phase: 'prep' })
  }

  useLayoutEffect(() => {
    if (!trans || trans.phase !== 'prep') return
    void vpRef.current?.offsetWidth
    const raf = requestAnimationFrame(() => {
      setTrans((cur) => (cur && cur.phase === 'prep' ? { ...cur, phase: 'run' } : cur))
    })
    return () => cancelAnimationFrame(raf)
  }, [trans?.phase, trans?.from, trans?.dir])

  useEffect(() => {
    if (!trans || trans.phase !== 'run') return
    goTimer.current = window.setTimeout(() => setTrans(null), 300)
    return () => clearTimeout(goTimer.current)
  }, [trans?.phase, trans?.from, trans?.dir])

  // Autoplay: advance every `interval` seconds when idle and visible
  useEffect(() => {
    if (interval < 3 || n < 2 || edit || hovered || focusedInput || swiping || docHidden) return
    const id = window.setTimeout(() => go((activeIdx + 1) % n, 1), interval * 1000)
    return () => clearTimeout(id)
  }, [interval, n, edit, hovered, focusedInput, swiping, docHidden, activeIdx])

  const openStackMenu = (x: number, y: number) => {
    const m = metaRef.current[activeInst.id]
    const activeP = ps.find((p) => p.id === activeInst.plugin)
    const activeDef = activeP?.widgets?.find((d) => d.id === activeInst.widget)
    const name = m?.name || loc(activeDef?.name) || activeInst.widget
    const title = m?.title || name
    openCtx(
      x,
      y,
      widgetMenu(activeInst, {
        size: leadSize,
        admin,
        active: m ? m.active : !!activeP?.enabled && !!activeDef,
        link: m ? m.link : null,
        reload: m ? m.reload : () => {},
        name,
        stackId,
        lead,
      }),
      'ctx-menu-widget',
      title,
    )
  }

  const onContextMenu = (e: MouseEvent) => {
    if (String(window.getSelection() || '')) return
    if (document.documentElement.classList.contains('is-dragging')) return e.preventDefault()
    e.preventDefault()
    if (edit && (e as PointerEvent).pointerType === 'touch') return
    openStackMenu(e.clientX, e.clientY)
  }

  const onPointerDown = (e: PointerEvent) => {
    const tg = e.target as HTMLElement
    if (edit) {
      if (tg.closest('.wg-actions,.wg-resize,.wg-stack-nav,.wg-stack-dots,input,textarea')) return
      beginReorder(e, cell.current!.parentElement as HTMLElement, lead.id, order, units)
      return
    }
    if (e.pointerType === 'mouse' && e.button !== 0) return
    if (tg.closest(SWIPE_SKIP)) return
    if (String(window.getSelection() || '')) return

    swipeCleanupRef.current?.()
    const pid = e.pointerId
    const sx = e.clientX
    const sy = e.clientY
    const stTime = performance.now()
    const isTouch = e.pointerType !== 'mouse'
    let locked = false
    let aborted = false
    let lpTimer = 0

    const cleanup = () => {
      clearTimeout(lpTimer)
      document.removeEventListener('pointermove', onMove)
      document.removeEventListener('pointerup', onUp)
      document.removeEventListener('pointercancel', onCancel)
      document.removeEventListener('touchmove', blockTouch)
      document.documentElement.classList.remove('is-swiping')
      try {
        cardRef.current?.releasePointerCapture(pid)
      } catch {}
      if (swipeCleanupRef.current === cleanup) swipeCleanupRef.current = null
    }
    swipeCleanupRef.current = cleanup

    if (isTouch) {
      lpTimer = window.setTimeout(() => {
        aborted = true
        cleanup()
        openStackMenu(sx, sy)
      }, 500)
    }

    const blockTouch = (ev: TouchEvent) => {
      if (locked && ev.cancelable) ev.preventDefault()
    }

    const onMove = (ev: PointerEvent) => {
      if (ev.pointerId !== pid || aborted) return
      const dx = ev.clientX - sx
      const dy = ev.clientY - sy
      if (!locked) {
        if (Math.hypot(dx, dy) > 8) clearTimeout(lpTimer)
        if (Math.hypot(dx, dy) <= 10) return
        if (n >= 2 && Math.abs(dx) > Math.abs(dy) * 1.2) {
          locked = true
          clearTimeout(lpTimer)
          window.getSelection()?.removeAllRanges()
          document.documentElement.classList.add('is-swiping')
          try {
            cardRef.current?.setPointerCapture(pid)
          } catch {}
          setSwiping(true)
          setDragDx(dx)
        } else {
          aborted = true
          cleanup()
        }
        return
      }
      setDragDx(dx)
    }

    const onUp = (ev: PointerEvent) => {
      if (ev.pointerId !== pid) return
      const dx = ev.clientX - sx
      const elapsed = Math.max(1, performance.now() - stTime)
      const wasLocked = locked
      cleanup()
      if (!wasLocked) return
      const swallow = (cev: Event) => {
        cev.stopPropagation()
        cev.preventDefault()
      }
      document.addEventListener('click', swallow, { capture: true, once: true })
      setTimeout(() => document.removeEventListener('click', swallow, true), 60)
      setSwiping(false)
      setDragDx(0)
      const width = vpRef.current?.clientWidth || cardRef.current?.clientWidth || 300
      const crossed = Math.abs(dx) > Math.min(80, width * 0.22) || (Math.abs(dx) / elapsed > 0.35 && Math.abs(dx) > 20)
      if (crossed && n >= 2) {
        if (dx < 0) go((activeIdx + 1) % n, 1, dx)
        else go((activeIdx - 1 + n) % n, -1, dx)
      }
    }

    const onCancel = (ev: PointerEvent) => {
      if (ev.pointerId !== pid) return
      const wasLocked = locked
      cleanup()
      if (wasLocked) {
        setSwiping(false)
        setDragDx(0)
      }
    }

    document.addEventListener('pointermove', onMove)
    document.addEventListener('pointerup', onUp)
    document.addEventListener('pointercancel', onCancel)
    document.addEventListener('touchmove', blockTouch, { passive: false })
  }

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
    const tg = e.target as HTMLElement | null
    if (tg && (tg.closest('input,textarea,select,.wg-grip,.wg-resize,[data-sort="1"]') || tg.isContentEditable)) return
    if (n < 2) return
    e.preventDefault()
    if (e.key === 'ArrowRight') go((activeIdx + 1) % n, 1)
    else go((activeIdx - 1 + n) % n, -1)
  }

  const peekIdx = swiping && n >= 2 ? (dragDx < 0 ? (activeIdx + 1) % n : dragDx > 0 ? (activeIdx - 1 + n) % n : -1) : -1
  const nextPreloadIdx = interval >= 3 && n >= 2 ? (activeIdx + 1) % n : -1

  const slideLayout = (k: number): { visible: boolean; anim: boolean; style?: Record<string, string | number> } => {
    if (swiping) {
      if (k === activeIdx) return { visible: true, anim: false, style: { transform: `translateX(${dragDx}px)` } }
      if (k === peekIdx) {
        const off = dragDx < 0 ? '100%' : '-100%'
        return { visible: true, anim: false, style: { transform: `translateX(calc(${off} + ${dragDx}px))` } }
      }
      return { visible: false, anim: false }
    }
    if (trans) {
      if (k === activeIdx) {
        if (trans.phase === 'prep') {
          const off = trans.dir > 0 ? '100%' : '-100%'
          return { visible: true, anim: false, style: { transform: `translateX(calc(${off} + ${trans.fromDx}px))`, opacity: 1 } }
        }
        return { visible: true, anim: true, style: { transform: 'translateX(0px)', opacity: 1 } }
      }
      if (k === trans.from) {
        if (trans.phase === 'prep') return { visible: true, anim: false, style: { transform: `translateX(${trans.fromDx}px)`, opacity: 1 } }
        const off = trans.dir > 0 ? '-100%' : '100%'
        return { visible: true, anim: true, style: { transform: `translateX(${off})`, opacity: 0.2 } }
      }
      return { visible: false, anim: false }
    }
    if (k === activeIdx) return { visible: true, anim: true }
    return { visible: false, anim: false }
  }

  const activeP = ps.find((x) => x.id === activeInst.plugin)
  const activeDef = activeP?.widgets?.find((d) => d.id === activeInst.widget)
  const activeEnabled = !!activeP?.enabled && !!activeDef
  const activeName = loc(activeDef?.name) || activeInst.widget

  return (
    <div
      class="wgi wgi-stack"
      ref={cell}
      style={cellVars(w)}
      data-wid={lead.id}
      data-stack-id={stackId}
      data-testid="widget-stack"
      data-index={activeIdx}
      data-count={n}
      data-interval={interval}
      data-w={w}
      data-h={lead.h || 0}
      role="region"
      aria-roledescription="carousel"
      aria-label={t('widget.stackAria', { n: activeIdx + 1, total: n })}
      tabIndex={0}
      onKeyDown={onKeyDown}
    >
      <section
        class="wg glass wg-stack"
        ref={cardRef}
        style={fixed ? { height: lead.h + 'px' } : undefined}
        data-fixed={fixed ? '1' : undefined}
        data-tone={activeTone}
        onContextMenu={onContextMenu}
        onDragStart={(e) => !edit && e.preventDefault()}
        onPointerDown={onPointerDown}
        onPointerEnter={(e) => {
          if (e.pointerType !== 'touch') setHovered(true)
        }}
        onPointerLeave={() => setHovered(false)}
        onFocusIn={(e) => {
          if ((e.target as HTMLElement).matches('input,textarea,select')) setFocusedInput(true)
        }}
        onFocusOut={(e) => {
          const next = e.relatedTarget as HTMLElement | null
          if (!next || !cardRef.current?.contains(next) || !next.matches('input,textarea,select')) setFocusedInput(false)
        }}
      >
        <div class="wg-stack-vp" ref={vpRef}>
          {items.map((it, k) => {
            const p = ps.find((x) => x.id === it.plugin)
            const def = p?.widgets?.find((d) => d.id === it.widget)
            const mode: DataMode = k === activeIdx ? 'active' : k === nextPreloadIdx ? 'preload' : 'idle'
            const sl = slideLayout(k)
            return (
              <StackSlide
                key={it.id}
                inst={it}
                p={p}
                def={def}
                edit={edit}
                mode={mode}
                isActive={k === activeIdx}
                visible={sl.visible}
                anim={sl.anim}
                slideStyle={sl.style}
                leadId={lead.id}
                order={order}
                units={units}
                onMeta={(id, meta) => {
                  metaRef.current[id] = meta
                }}
                onTone={setActiveTone}
              />
            )
          })}
        </div>

        {n > 1 && (
          <>
            <button
              type="button"
              class="wg-stack-nav prev"
              data-testid="widget-stack-prev"
              aria-label={t('widget.stackPrev')}
              title={t('widget.stackPrev')}
              onClick={(e) => {
                e.stopPropagation()
                go((activeIdx - 1 + n) % n, -1)
              }}
            >
              <Icon n="chevron-left" size={16} />
            </button>
            <button
              type="button"
              class="wg-stack-nav next"
              data-testid="widget-stack-next"
              aria-label={t('widget.stackNext')}
              title={t('widget.stackNext')}
              onClick={(e) => {
                e.stopPropagation()
                go((activeIdx + 1) % n, 1)
              }}
            >
              <Icon n="chevron-right" size={16} />
            </button>
            <div class="wg-stack-dots" data-testid="widget-stack-dots">
              {items.map((it, k) => {
                const p = ps.find((x) => x.id === it.plugin)
                const def = p?.widgets?.find((d) => d.id === it.widget)
                const slideTitle = getCachedView(it.id)?.title || loc(def?.name) || it.widget
                return (
                  <button
                    key={it.id}
                    type="button"
                    data-testid="widget-stack-dot"
                    data-index={k}
                    aria-current={k === activeIdx ? 'true' : undefined}
                    title={slideTitle}
                    aria-label={t('widget.stackSlide', { n: k + 1, total: n })}
                    onClick={(e) => {
                      e.stopPropagation()
                      if (k !== activeIdx) go(k, k > activeIdx ? 1 : -1)
                    }}
                  />
                )
              })}
            </div>
          </>
        )}

        {edit && (
          <>
            <span class="cap-actions wg-actions">
              {activeEnabled && (
                <button
                  class="mini"
                  aria-label={t('widget.edit')}
                  title={t('widget.edit')}
                  data-testid={'widget-edit-' + activeInst.id}
                  onClick={() => (modal.value = { kind: 'widget', id: activeInst.id })}
                >
                  <Icon n="pencil" size={12} />
                </button>
              )}
              <button
                class="mini"
                aria-label={t('widget.stackManage')}
                title={t('widget.stackManage')}
                data-testid={'widget-stack-manage-' + stackId}
                onClick={() => (modal.value = { kind: 'widget', stackId })}
              >
                <Icon n="layers" size={12} />
              </button>
              <button
                class="mini"
                aria-label={t('widget.more')}
                title={t('widget.more')}
                aria-haspopup="menu"
                data-testid={'widget-more-' + activeInst.id}
                onClick={(e) => {
                  const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
                  openStackMenu(r.left, r.bottom + 4)
                }}
              >
                <Icon n="ellipsis" size={12} />
              </button>
              <button
                class="mini danger"
                aria-label={t('widget.delete')}
                title={t('widget.delete')}
                data-testid={'widget-delete-' + activeInst.id}
                onClick={() => askDelete(activeInst, activeName)}
              >
                <Icon n="x" size={12} />
              </button>
            </span>
            <button
              class="wg-resize"
              aria-label={t('widget.resize')}
              title={t('widget.resizeTip')}
              data-testid={'widget-resize-' + stackId}
              onPointerDown={(e) => {
                e.stopPropagation()
                beginResize(e, cell.current!, lead, leadSize, stackId)
              }}
              onDblClick={() => lead.h && patchStack(stackId, { h: 0 })}
              onKeyDown={(e) => resizeKey(e, cell.current!, lead, stackId)}
            >
              <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
                <path d="M14 6 6 14M14 10l-4 4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
              </svg>
            </button>
          </>
        )}
      </section>
    </div>
  )
}

export function StackManageModal({ stackId }: { stackId: string }) {
  const ps = plugins.value
  const members = widgets.value
    .filter((w) => w.stack_id === stackId)
    .sort((a, b) => (a.stack_order || 0) - (b.stack_order || 0))
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (members.length <= 1) closeModal()
  }, [members.length])

  if (members.length <= 1) return null

  const curInterval = members[0]?.stack_interval || 0
  const intervalOpts = curInterval > 0 && !INTERVAL_OPTS.includes(curInterval) ? [0, ...[...INTERVAL_OPTS.slice(1), curInterval].sort((a, b) => a - b)] : INTERVAL_OPTS

  const move = async (i: number, d: -1 | 1) => {
    const j = i + d
    if (j < 0 || j >= members.length) return
    const next = members.map((m) => m.id)
    ;[next[i], next[j]] = [next[j], next[i]]
    setBusy(true)
    await patchStack(stackId, { order: next })
    setBusy(false)
  }

  const unstack = async (id: string) => {
    setBusy(true)
    await patchStack(stackId, { remove_id: id }, t('widget.stackRemoved'))
    setBusy(false)
  }

  const dissolve = async () => {
    setBusy(true)
    const ok = await patchStack(stackId, { dissolve: true }, t('widget.stackDissolved'))
    setBusy(false)
    if (ok) closeModal()
  }

  return (
    <Modal
      title={t('widget.stackManageTitle')}
      onClose={closeModal}
      testid="widget-stack-modal"
      focusFirst={false}
      footer={
        <>
          <button type="button" class="btn danger left" data-testid="widget-stack-dissolve" disabled={busy} onClick={dissolve}>
            {t('widget.stackDissolve')}
          </button>
          <button type="button" class="btn primary" data-testid="widget-stack-close" onClick={closeModal}>
            {t('top.done')}
          </button>
        </>
      }
    >
      <div class="form">
        <div class="field">
          <label>{t('widget.stackSlides')}</label>
          <ul class="wg-stack-list">
            {members.map((w, i) => {
              const p = ps.find((x) => x.id === w.plugin)
              const def = p?.widgets?.find((d) => d.id === w.widget)
              const cv = getCachedView(w.id)
              const ic = wIcon(cv?.icon) || wIcon(p?.icon) || 'puzzle'
              const title = cv?.title || loc(def?.name) || w.widget
              const pName = loc(p?.name) || w.plugin
              return (
                <li class="wg-stack-item" key={w.id} data-testid={'widget-stack-item-' + w.id}>
                  <span class="wg-stack-ico">
                    <Icon n={ic} size={16} />
                  </span>
                  <div class="wg-stack-meta">
                    <b>{title}</b>
                    <small>{pName}</small>
                  </div>
                  <div class="wg-stack-btns">
                    <button
                      type="button"
                      class="ib"
                      data-testid={'widget-stack-up-' + w.id}
                      disabled={i === 0 || busy}
                      aria-label={t('widget.stackUp')}
                      title={t('widget.stackUp')}
                      onClick={() => move(i, -1)}
                    >
                      <Icon n="chevron-up" size={15} />
                    </button>
                    <button
                      type="button"
                      class="ib"
                      data-testid={'widget-stack-down-' + w.id}
                      disabled={i === members.length - 1 || busy}
                      aria-label={t('widget.stackDown')}
                      title={t('widget.stackDown')}
                      onClick={() => move(i, 1)}
                    >
                      <Icon n="chevron-down" size={15} />
                    </button>
                    <button
                      type="button"
                      class="ib danger"
                      data-testid={'widget-stack-unstack-' + w.id}
                      disabled={busy}
                      aria-label={t('widget.stackRemove')}
                      title={t('widget.stackRemove')}
                      onClick={() => unstack(w.id)}
                    >
                      <Icon n="x" size={15} />
                    </button>
                  </div>
                </li>
              )
            })}
          </ul>
        </div>
        <div class="field">
          <label for="wg-stack-interval">{t('widget.stackAutoplay')}</label>
          <select
            id="wg-stack-interval"
            data-testid="widget-stack-interval"
            value={String(curInterval)}
            disabled={busy}
            onChange={(e) => patchStack(stackId, { interval: Number((e.currentTarget as HTMLSelectElement).value) })}
          >
            {intervalOpts.map((sec) => (
              <option key={sec} value={String(sec)}>
                {sec === 0 ? t('widget.stackAutoplayOff') : t('widget.stackAutoplaySec', { s: sec })}
              </option>
            ))}
          </select>
        </div>
      </div>
    </Modal>
  )
}

export function StackJoinModal({ widgetId }: { widgetId: string }) {
  const ps = plugins.value
  const ws = curWs.value
  const edit = editMode.value && isAdmin.value
  const [busy, setBusy] = useState(false)
  const source = widgets.value.find((w) => w.id === widgetId)

  useEffect(() => {
    if (!source) closeModal()
  }, [!source])

  if (!source || !ws) return null

  const mine = widgets.value.filter((w) => !w.workspace_id || w.workspace_id === ws.id).sort((a, b) => a.sort - b.sort)
  const shown = edit ? mine : mine.filter((w) => ps.find((p) => p.id === w.plugin)?.enabled)
  const units = groupWidgetUnits(shown).filter((u) => {
    if (u.kind === 'single') return u.inst.id !== widgetId
    if (u.items.some((x) => x.id === widgetId)) return false
    return stackTotalCount(u.stackId) < 10
  })

  const join = async (targetLeadId: string) => {
    setBusy(true)
    const ok = await stackWidgets(widgetId, targetLeadId)
    setBusy(false)
    if (ok) closeModal()
  }

  return (
    <Modal title={t('widget.stackJoinTitle')} onClose={closeModal} testid="widget-stack-join-modal" focusFirst={false}>
      <p class="hint top">{t('widget.stackJoinHint')}</p>
      {!units.length ? (
        <p class="hint">{t('widget.stackJoinEmpty')}</p>
      ) : (
        <ul class="wg-stack-join-list">
          {units.map((u) => {
            const lead = u.kind === 'stack' ? u.lead : u.inst
            const targetId = unitKey(u)
            const p = ps.find((x) => x.id === lead.plugin)
            const def = p?.widgets?.find((d) => d.id === lead.widget)
            const cv = getCachedView(lead.id)
            const title = cv?.title || loc(def?.name) || lead.widget
            const sub = u.kind === 'stack' ? t('widget.stackCount', { n: u.items.length }) : loc(p?.name) || lead.plugin
            const ic = u.kind === 'stack' ? 'layers' : wIcon(cv?.icon) || wIcon(p?.icon) || 'puzzle'
            return (
              <li key={targetId}>
                <button
                  type="button"
                  class="wg-stack-join-btn"
                  data-testid={'widget-stack-join-' + targetId}
                  disabled={busy}
                  onClick={() => join(targetId)}
                >
                  <span class="wg-stack-ico">
                    <Icon n={ic} size={16} />
                  </span>
                  <div class="wg-stack-meta">
                    <b>{title}</b>
                    <small>{sub}</small>
                  </div>
                </button>
              </li>
            )
          })}
        </ul>
      )}
    </Modal>
  )
}
