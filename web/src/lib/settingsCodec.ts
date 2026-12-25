import { DEFAULT_SETTINGS, type ColorScheme, type Settings, type SnapshotFrequency } from "../types"

const WEEKDAY_LABELS = ["日", "一", "二", "三", "四", "五", "六"]

export function parseSettings(s: Record<string, string>): Settings {
  const parsedFrequency: SnapshotFrequency =
    s.snapshotFrequency === "daily" ||
    s.snapshotFrequency === "weekly" ||
    s.snapshotFrequency === "monthly" ||
    s.snapshotFrequency === "off"
      ? s.snapshotFrequency
      : DEFAULT_SETTINGS.snapshotFrequency
  const parsedWeekday =
    s.snapshotWeekday != null ? Number(s.snapshotWeekday) : DEFAULT_SETTINGS.snapshotWeekday
  const parsedDayOfMonth =
    s.snapshotDayOfMonth != null
      ? Number(s.snapshotDayOfMonth)
      : DEFAULT_SETTINGS.snapshotDayOfMonth

  return {
    driftThreshold:
      s.driftThreshold != null ? Number(s.driftThreshold) : DEFAULT_SETTINGS.driftThreshold,
    syncInterval: s.syncInterval != null ? Number(s.syncInterval) : DEFAULT_SETTINGS.syncInterval,
    colorScheme: (s.colorScheme as ColorScheme) || DEFAULT_SETTINGS.colorScheme,
    snapshotFrequency: parsedFrequency,
    snapshotTime: s.snapshotTime || DEFAULT_SETTINGS.snapshotTime,
    snapshotWeekday: Number.isFinite(parsedWeekday)
      ? parsedWeekday
      : DEFAULT_SETTINGS.snapshotWeekday,
    snapshotDayOfMonth: Number.isFinite(parsedDayOfMonth)
      ? parsedDayOfMonth
      : DEFAULT_SETTINGS.snapshotDayOfMonth,
    snapshotTimezone: s.snapshotTimezone || DEFAULT_SETTINGS.snapshotTimezone,
    snapshotSyncBefore: s.snapshotSyncBefore !== "false",
    targetStocks: s.targetStocks != null ? Number(s.targetStocks) : DEFAULT_SETTINGS.targetStocks,
    targetBonds: s.targetBonds != null ? Number(s.targetBonds) : DEFAULT_SETTINGS.targetBonds,
    targetCash: s.targetCash != null ? Number(s.targetCash) : DEFAULT_SETTINGS.targetCash,
    targetCommodities:
      s.targetCommodities != null
        ? Number(s.targetCommodities)
        : s.targetGold != null
          ? Number(s.targetGold)
          : DEFAULT_SETTINGS.targetCommodities,
    targetCrypto: s.targetCrypto != null ? Number(s.targetCrypto) : DEFAULT_SETTINGS.targetCrypto,
    targetRealEstate:
      s.targetRealEstate != null ? Number(s.targetRealEstate) : DEFAULT_SETTINGS.targetRealEstate,
    targetOther: s.targetOther != null ? Number(s.targetOther) : DEFAULT_SETTINGS.targetOther,
    telegramBotToken: s.telegramBotToken || DEFAULT_SETTINGS.telegramBotToken,
    telegramChatID: s.telegramChatID || DEFAULT_SETTINGS.telegramChatID,
    telegramEnabled: s.telegramEnabled === "true",
    telegramPriceAlert: s.telegramPriceAlert !== "false",
    telegramDriftAlert: s.telegramDriftAlert !== "false",
    telegramSummary: s.telegramSummary !== "false",
    telegramPriceThreshold:
      s.telegramPriceThreshold != null
        ? Number(s.telegramPriceThreshold)
        : DEFAULT_SETTINGS.telegramPriceThreshold,
    telegramSummaryInterval: s.telegramSummaryInterval || DEFAULT_SETTINGS.telegramSummaryInterval,
    displayCurrency: s.displayCurrency || DEFAULT_SETTINGS.displayCurrency,
    barkDeviceKey: s.barkDeviceKey || DEFAULT_SETTINGS.barkDeviceKey,
    barkServerURL: s.barkServerURL || DEFAULT_SETTINGS.barkServerURL,
    barkEnabled: s.barkEnabled === "true",
    barkPriceAlert: s.barkPriceAlert !== "false",
    barkDriftAlert: s.barkDriftAlert !== "false",
    barkSummary: s.barkSummary !== "false",
    barkPriceThreshold:
      s.barkPriceThreshold != null
        ? Number(s.barkPriceThreshold)
        : DEFAULT_SETTINGS.barkPriceThreshold,
    barkSummaryInterval: s.barkSummaryInterval || DEFAULT_SETTINGS.barkSummaryInterval,
  }
}

export function serializeSettings(settings: Settings): Record<string, string> {
  return {
    driftThreshold: String(settings.driftThreshold),
    syncInterval: String(settings.syncInterval),
    colorScheme: settings.colorScheme,
    snapshotFrequency: settings.snapshotFrequency,
    snapshotTime: settings.snapshotTime,
    snapshotWeekday: String(settings.snapshotWeekday),
    snapshotDayOfMonth: String(settings.snapshotDayOfMonth),
    snapshotTimezone: settings.snapshotTimezone,
    snapshotSyncBefore: String(settings.snapshotSyncBefore),
    targetStocks: String(settings.targetStocks),
    targetBonds: String(settings.targetBonds),
    targetCash: String(settings.targetCash),
    targetCommodities: String(settings.targetCommodities),
    targetCrypto: String(settings.targetCrypto),
    targetRealEstate: String(settings.targetRealEstate),
    targetOther: String(settings.targetOther),
    telegramBotToken: settings.telegramBotToken,
    telegramChatID: settings.telegramChatID,
    telegramEnabled: String(settings.telegramEnabled),
    telegramPriceAlert: String(settings.telegramPriceAlert),
    telegramDriftAlert: String(settings.telegramDriftAlert),
    telegramSummary: String(settings.telegramSummary),
    telegramPriceThreshold: String(settings.telegramPriceThreshold),
    telegramSummaryInterval: settings.telegramSummaryInterval,
    displayCurrency: settings.displayCurrency,
    barkDeviceKey: settings.barkDeviceKey,
    barkServerURL: settings.barkServerURL,
    barkEnabled: String(settings.barkEnabled),
    barkPriceAlert: String(settings.barkPriceAlert),
    barkDriftAlert: String(settings.barkDriftAlert),
    barkSummary: String(settings.barkSummary),
    barkPriceThreshold: String(settings.barkPriceThreshold),
    barkSummaryInterval: settings.barkSummaryInterval,
  }
}

export function formatAutoSnapshotLabel(settings: Settings): string | undefined {
  if (settings.snapshotFrequency === "off") return undefined
  if (settings.snapshotFrequency === "daily") {
    return `每日 ${settings.snapshotTime}`
  }
  if (settings.snapshotFrequency === "weekly") {
    return `每周${WEEKDAY_LABELS[settings.snapshotWeekday] ?? "五"} ${settings.snapshotTime}`
  }
  return `每月${settings.snapshotDayOfMonth >= 31 ? "月末" : `${settings.snapshotDayOfMonth}日`} ${settings.snapshotTime}`
}
