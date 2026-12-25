import { useCallback, useEffect, useLayoutEffect, useState } from "react"

const PRIVACY_STORAGE_KEY = "privacyMode"

function getStoredPrivacyMode(): boolean {
  try {
    return localStorage.getItem(PRIVACY_STORAGE_KEY) === "true"
  } catch {
    return false
  }
}

export function usePrivacyMode() {
  const [privacyMode, setPrivacyMode] = useState<boolean>(() => getStoredPrivacyMode())

  useLayoutEffect(() => {
    document.documentElement.dataset.privacy = privacyMode ? "masked" : "visible"
    try {
      localStorage.setItem(PRIVACY_STORAGE_KEY, String(privacyMode))
    } catch {
      // Ignore localStorage errors
    }
  }, [privacyMode])

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.altKey && !event.ctrlKey && !event.metaKey && event.code === "KeyP") {
        const target = event.target as HTMLElement | null
        if (
          target &&
          (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable)
        ) {
          return
        }
        event.preventDefault()
        setPrivacyMode((prev) => !prev)
      }
    }
    window.addEventListener("keydown", handleKeyDown)
    return () => window.removeEventListener("keydown", handleKeyDown)
  }, [])

  const togglePrivacyMode = useCallback(() => {
    setPrivacyMode((prev) => !prev)
  }, [])

  return { privacyMode, togglePrivacyMode }
}
