import { useSyncExternalStore } from "react"

function getMediaQueryList(query: string): MediaQueryList | null {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return null
  }
  return window.matchMedia(query)
}

export function useMediaQuery(query: string, defaultMatches = true): boolean {
  return useSyncExternalStore(
    (onStoreChange) => {
      const mql = getMediaQueryList(query)
      if (!mql) return () => {}
      if (typeof mql.addEventListener === "function") {
        mql.addEventListener("change", onStoreChange)
        return () => mql.removeEventListener("change", onStoreChange)
      }
      // Fallback for older browsers implementing only addListener/removeListener
      mql.addListener(onStoreChange)
      return () => mql.removeListener(onStoreChange)
    },
    () => {
      const mql = getMediaQueryList(query)
      return mql ? mql.matches : defaultMatches
    },
    () => defaultMatches
  )
}
