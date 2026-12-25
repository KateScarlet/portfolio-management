import { describe, expect, it } from "vite-plus/test"
import { formatSyncTime } from "./utils"

describe("formatSyncTime", () => {
  it("returns fallback when timestamp is missing or invalid", () => {
    expect(formatSyncTime(undefined)).toBe("尚未同步")
    expect(formatSyncTime("")).toBe("尚未同步")
    expect(formatSyncTime("not-a-date")).toBe("尚未同步")
  })

  it("formats a valid ISO timestamp in zh-CN locale", () => {
    const formatted = formatSyncTime("2026-06-15T10:30:00Z")
    expect(formatted).not.toBe("尚未同步")
    expect(formatted).toMatch(/\d{2}\/\d{2}/)
    expect(formatted).toMatch(/\d{2}:\d{2}/)
  })
})
