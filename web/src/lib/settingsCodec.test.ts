import { describe, expect, it } from "vite-plus/test"
import { DEFAULT_SETTINGS, type Settings } from "../types"
import { formatAutoSnapshotLabel, parseSettings, serializeSettings } from "./settingsCodec"

describe("settingsCodec", () => {
  it("returns defaults when raw settings map is empty", () => {
    expect(parseSettings({})).toEqual(DEFAULT_SETTINGS)
  })

  it("falls back to legacy targetGold when targetCommodities is absent", () => {
    const parsed = parseSettings({ targetGold: "30" })
    expect(parsed.targetCommodities).toBe(30)

    const preferred = parseSettings({ targetGold: "30", targetCommodities: "15" })
    expect(preferred.targetCommodities).toBe(15)
  })

  it("falls back on invalid frequency and non-finite snapshot day/weekday", () => {
    const parsed = parseSettings({
      snapshotFrequency: "hourly",
      snapshotWeekday: "not-a-number",
      snapshotDayOfMonth: "Infinity",
    })
    expect(parsed.snapshotFrequency).toBe(DEFAULT_SETTINGS.snapshotFrequency)
    expect(parsed.snapshotWeekday).toBe(DEFAULT_SETTINGS.snapshotWeekday)
    expect(parsed.snapshotDayOfMonth).toBe(DEFAULT_SETTINGS.snapshotDayOfMonth)
  })

  it("round-trips serialized settings accurately", () => {
    const custom: Settings = {
      ...DEFAULT_SETTINGS,
      driftThreshold: 8,
      syncInterval: 120,
      colorScheme: "red-up",
      snapshotFrequency: "weekly",
      snapshotTime: "21:30",
      snapshotWeekday: 3,
      snapshotDayOfMonth: 15,
      snapshotTimezone: "UTC",
      snapshotSyncBefore: false,
      targetStocks: 30,
      targetBonds: 20,
      targetCash: 20,
      targetCommodities: 10,
      targetCrypto: 10,
      targetRealEstate: 5,
      targetOther: 5,
      telegramBotToken: "bot-token",
      telegramChatID: "12345",
      telegramEnabled: true,
      telegramPriceAlert: false,
      telegramDriftAlert: true,
      telegramSummary: false,
      telegramPriceThreshold: 5,
      telegramSummaryInterval: "weekly",
      displayCurrency: "USD",
      barkDeviceKey: "bark-key",
      barkServerURL: "https://bark.example.com",
      barkEnabled: true,
      barkPriceAlert: false,
      barkDriftAlert: false,
      barkSummary: true,
      barkPriceThreshold: 3,
      barkSummaryInterval: "daily",
    }

    expect(parseSettings(serializeSettings(custom))).toEqual(custom)
  })

  it("formats auto snapshot labels for all frequencies", () => {
    expect(formatAutoSnapshotLabel({ ...DEFAULT_SETTINGS, snapshotFrequency: "off" })).toBe(
      undefined
    )
    expect(
      formatAutoSnapshotLabel({
        ...DEFAULT_SETTINGS,
        snapshotFrequency: "daily",
        snapshotTime: "20:00",
      })
    ).toBe("每日 20:00")
    expect(
      formatAutoSnapshotLabel({
        ...DEFAULT_SETTINGS,
        snapshotFrequency: "weekly",
        snapshotWeekday: 5,
        snapshotTime: "18:00",
      })
    ).toBe("每周五 18:00")
    expect(
      formatAutoSnapshotLabel({
        ...DEFAULT_SETTINGS,
        snapshotFrequency: "weekly",
        snapshotWeekday: 99,
        snapshotTime: "18:00",
      })
    ).toBe("每周五 18:00")
    expect(
      formatAutoSnapshotLabel({
        ...DEFAULT_SETTINGS,
        snapshotFrequency: "monthly",
        snapshotDayOfMonth: 15,
        snapshotTime: "09:00",
      })
    ).toBe("每月15日 09:00")
    expect(
      formatAutoSnapshotLabel({
        ...DEFAULT_SETTINGS,
        snapshotFrequency: "monthly",
        snapshotDayOfMonth: 31,
        snapshotTime: "23:59",
      })
    ).toBe("每月月末 23:59")
  })
})
