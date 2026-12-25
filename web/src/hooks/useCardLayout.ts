import { useCallback, useEffect, useRef, useState } from "react"
import * as api from "../api"
import {
  DEFAULT_PORTFOLIO_CARD_LAYOUT,
  type PortfolioCardId,
  type PortfolioCardLayoutItem,
  loadCardLayout,
  normalizeCardLayout,
  saveCardLayout,
} from "../lib/cardLayout"

export function useCardLayout(userId: string | undefined, reloadNonce: number) {
  const [cardLayout, setCardLayout] = useState<PortfolioCardLayoutItem[]>(() => loadCardLayout())
  const [editingLayout, setEditingLayout] = useState(false)
  const [layoutSaving, setLayoutSaving] = useState(false)
  const [layoutSaveError, setLayoutSaveError] = useState("")
  const [draggingCardId, setDraggingCardId] = useState<PortfolioCardId | null>(null)
  const [dragOverCardId, setDragOverCardId] = useState<PortfolioCardId | null>(null)
  const cardLayoutRef = useRef<PortfolioCardLayoutItem[]>(cardLayout)
  const layoutSaveSeqRef = useRef(0)

  useEffect(() => {
    cardLayoutRef.current = cardLayout
  }, [cardLayout])

  const applyCachedLayout = useCallback((uid: string) => {
    const cached = loadCardLayout(uid)
    cardLayoutRef.current = cached
    setCardLayout(cached)
    setLayoutSaveError("")
  }, [])

  useEffect(() => {
    if (!userId) return
    let cancelled = false
    api
      .fetchCardLayout()
      .then((res) => {
        if (cancelled) return
        const normalized = normalizeCardLayout(res.layout)
        cardLayoutRef.current = normalized
        setCardLayout(normalized)
        setLayoutSaveError("")
        saveCardLayout(normalized, userId)
      })
      .catch((e) => {
        console.error("Failed to load card layout", e)
      })
    return () => {
      cancelled = true
    }
  }, [userId, reloadNonce])

  const updateCardLayout = useCallback(
    (updater: (prev: PortfolioCardLayoutItem[]) => PortfolioCardLayoutItem[]) => {
      const next = updater(cardLayoutRef.current)
      cardLayoutRef.current = next
      setCardLayout(next)
      saveCardLayout(next, userId)
      if (!userId) return
      const seq = ++layoutSaveSeqRef.current
      setLayoutSaving(true)
      setLayoutSaveError("")
      api
        .updateCardLayout(next)
        .then((res) => {
          if (layoutSaveSeqRef.current !== seq) return
          const normalized = normalizeCardLayout(res.layout)
          cardLayoutRef.current = normalized
          setCardLayout(normalized)
          saveCardLayout(normalized, userId)
        })
        .catch((err) => {
          if (layoutSaveSeqRef.current !== seq) return
          console.error("Failed to save card layout", err)
          setLayoutSaveError(err instanceof Error ? err.message : "布局保存失败")
        })
        .finally(() => {
          if (layoutSaveSeqRef.current === seq) {
            setLayoutSaving(false)
          }
        })
    },
    [userId]
  )

  const resetCardLayout = useCallback(() => {
    updateCardLayout(() => DEFAULT_PORTFOLIO_CARD_LAYOUT.map((item) => ({ ...item })))
  }, [updateCardLayout])

  return {
    cardLayout,
    editingLayout,
    setEditingLayout,
    layoutSaving,
    layoutSaveError,
    draggingCardId,
    setDraggingCardId,
    dragOverCardId,
    setDragOverCardId,
    applyCachedLayout,
    updateCardLayout,
    resetCardLayout,
  }
}
