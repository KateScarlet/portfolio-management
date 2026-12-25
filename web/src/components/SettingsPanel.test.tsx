import { fireEvent, render, screen, waitFor } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vite-plus/test"
import * as api from "../api"
import { DEFAULT_SETTINGS, Settings } from "../types"
import SettingsPanel from "./SettingsPanel"
import { ToastContext } from "./toast-context"

vi.mock("../api", () => ({
  fetchMarketSources: vi.fn(),
  updateMarketSources: vi.fn(),
  testMarketSourcesStream: vi.fn(),
  fetchSnapshotStatus: vi.fn(),
  downloadBackup: vi.fn(),
  restoreBackup: vi.fn(),
  downloadPortfolioCSV: vi.fn(),
  downloadHoldingsCSVTemplate: vi.fn(),
  importHoldingsCSV: vi.fn(),
  fetchOIDCConfig: vi.fn(),
  updateOIDCConfig: vi.fn(),
  fetchWebAuthnConfig: vi.fn(),
  updateWebAuthnConfig: vi.fn(),
  webAuthnListCredentials: vi.fn(),
  webAuthnRegisterStart: vi.fn(),
  webAuthnRegisterFinish: vi.fn(),
  webAuthnDeleteCredential: vi.fn(),
  testTelegramConnection: vi.fn(),
  testTelegramMessage: vi.fn(),
  testBarkConnection: vi.fn(),
  testBarkMessage: vi.fn(),
}))

const showToast = vi.fn()

function renderPanel({
  role = "user",
  settings = DEFAULT_SETTINGS,
  onSave = vi.fn().mockResolvedValue(undefined),
  onDataChanged = vi.fn().mockResolvedValue(undefined),
}: {
  role?: "admin" | "user"
  settings?: Settings
  onSave?: (settings: Settings) => void | Promise<void>
  onDataChanged?: () => void | Promise<void>
} = {}) {
  return {
    onSave,
    onDataChanged,
    ...render(
      <ToastContext.Provider value={{ showToast }}>
        <SettingsPanel
          settings={settings}
          onSave={onSave}
          userRole={role}
          portfolioId="portfolio-1"
          onDataChanged={onDataChanged}
        />
      </ToastContext.Provider>
    ),
  }
}

describe("SettingsPanel", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(api.fetchMarketSources).mockResolvedValue({
      available: {},
      config: {},
      sourceNames: {},
    })
    vi.mocked(api.fetchSnapshotStatus).mockResolvedValue({
      enabled: false,
      frequency: "off",
      running: false,
    })
    vi.mocked(api.updateMarketSources).mockResolvedValue({ status: "ok" })
    vi.mocked(api.webAuthnListCredentials).mockResolvedValue([])
    vi.mocked(api.fetchOIDCConfig).mockResolvedValue({
      enabled: false,
      issuer: "",
      clientID: "",
      clientSecret: "",
      redirectURL: "",
    })
    vi.mocked(api.updateOIDCConfig).mockImplementation(async (config) => config)
    vi.mocked(api.fetchWebAuthnConfig).mockResolvedValue({
      enabled: false,
      rpid: "",
      rpOrigins: [],
    })
    vi.mocked(api.updateWebAuthnConfig).mockImplementation(async (config) => config)
  })

  it("separates portfolio settings from user settings", async () => {
    renderPanel()
    fireEvent.click(screen.getByTitle("设置"))

    expect(screen.getByRole("tab", { name: "组合设置" })).toHaveAttribute("aria-selected", "true")
    expect(screen.getByText("再平衡漂移阈值")).toBeInTheDocument()
    expect(screen.queryByRole("tab", { name: "系统设置" })).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "显示" }))
    expect(screen.getByText("涨跌配色")).toBeInTheDocument()
    expect(screen.getByText("显示币种")).toBeInTheDocument()

    fireEvent.click(screen.getByRole("tab", { name: "用户设置" }))
    await waitFor(() => expect(screen.getByText("行情源配置")).toBeInTheDocument())
    expect(screen.queryByText("涨跌配色")).not.toBeInTheDocument()
    expect(screen.queryByText("显示币种")).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "安全" }))
    await waitFor(() => expect(screen.getByText("Passkey 管理")).toBeInTheDocument())
    expect(screen.queryByText("SSO 登录 (OIDC)")).not.toBeInTheDocument()
  })

  it("shows system settings only to administrators", async () => {
    renderPanel({ role: "admin" })
    fireEvent.click(screen.getByTitle("设置"))
    fireEvent.click(screen.getByRole("tab", { name: "系统设置" }))

    await waitFor(() => expect(screen.getByText("SSO 登录 (OIDC)")).toBeInTheDocument())
    expect(screen.getByText("Passkey 登录 (WebAuthn)")).toBeInTheDocument()
    expect(screen.queryByText("Passkey 管理")).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "保存" }))
    await waitFor(() => expect(api.updateOIDCConfig).toHaveBeenCalledOnce())
    expect(api.updateWebAuthnConfig).toHaveBeenCalledOnce()
    expect(api.updateMarketSources).toHaveBeenCalledOnce()
  })

  it("preserves drafts across tabs and discards them after cancelling", async () => {
    const { onSave } = renderPanel()
    fireEvent.click(screen.getByTitle("设置"))
    fireEvent.click(screen.getByRole("button", { name: "显示" }))
    fireEvent.click(screen.getByRole("button", { name: "USD $" }))
    fireEvent.click(screen.getByRole("tab", { name: "用户设置" }))
    fireEvent.click(screen.getByRole("tab", { name: "组合设置" }))
    fireEvent.click(screen.getByRole("button", { name: "显示" }))
    fireEvent.click(screen.getByRole("button", { name: "保存" }))

    await waitFor(() => expect(showToast).toHaveBeenCalledWith("设置保存成功", "success"))
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ displayCurrency: "USD" }))
    expect(api.updateMarketSources).toHaveBeenCalledOnce()

    fireEvent.click(screen.getByTitle("设置"))
    fireEvent.click(screen.getByRole("button", { name: "显示" }))
    fireEvent.click(screen.getByRole("button", { name: "EUR €" }))
    fireEvent.click(screen.getByRole("button", { name: "取消" }))
    fireEvent.click(screen.getByTitle("设置"))
    fireEvent.click(screen.getByRole("button", { name: "显示" }))
    fireEvent.click(screen.getByRole("button", { name: "保存" }))

    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(2))
    expect(onSave).toHaveBeenLastCalledWith(
      expect.objectContaining({ displayCurrency: DEFAULT_SETTINGS.displayCurrency })
    )
  })

  it("keeps the dialog and draft open when saving fails", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {})
    try {
      const onSave = vi.fn().mockRejectedValue(new Error("network unavailable"))
      renderPanel({ onSave })
      fireEvent.click(screen.getByTitle("设置"))
      fireEvent.click(screen.getByRole("button", { name: "显示" }))
      fireEvent.click(screen.getByRole("button", { name: "USD $" }))
      fireEvent.click(screen.getByRole("button", { name: "保存" }))

      await waitFor(() =>
        expect(showToast).toHaveBeenCalledWith("设置保存失败：network unavailable", "error")
      )
      expect(screen.getByRole("button", { name: "保存" })).toBeInTheDocument()

      fireEvent.click(screen.getByRole("button", { name: "保存" }))
      await waitFor(() =>
        expect(onSave).toHaveBeenLastCalledWith(expect.objectContaining({ displayCurrency: "USD" }))
      )
    } finally {
      errorSpy.mockRestore()
    }
  })

  it.each([
    ["股票", 0, -25, "targetStocks", "targetBonds"],
    ["债券", 0, 25, "targetBonds", "targetStocks"],
    ["现金", 2, -25, "targetCash", "targetCommodities"],
    ["商品", 2, 25, "targetCommodities", "targetCash"],
  ] as const)(
    "allows %s target allocation to be dragged to zero and saved",
    async (assetName, handleIndex, deltaX, zeroKey, adjacentKey) => {
      const { baseElement, onSave } = renderPanel()
      fireEvent.click(screen.getByTitle("设置"))

      const handles = baseElement.querySelectorAll<HTMLElement>(".cursor-col-resize")
      const handle = handles[handleIndex]
      const bar = handle.parentElement?.parentElement
      expect(handle).toBeDefined()
      expect(bar).not.toBeNull()

      Object.defineProperty(handle, "setPointerCapture", { value: vi.fn() })
      vi.spyOn(bar as HTMLElement, "getBoundingClientRect").mockReturnValue({
        width: 100,
        height: 40,
        top: 0,
        right: 100,
        bottom: 40,
        left: 0,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      })

      fireEvent.pointerDown(handle, { clientX: 50, pointerId: 1 })
      fireEvent.pointerMove(window, { clientX: 50 + deltaX, pointerId: 1 })
      fireEvent.pointerUp(window, { pointerId: 1 })

      expect(screen.getByLabelText(`${assetName}目标占比`)).toHaveValue(0)
      fireEvent.click(screen.getByRole("button", { name: "保存" }))

      await waitFor(() => expect(onSave).toHaveBeenCalledOnce())
      const saved = vi.mocked(onSave).mock.calls[0][0]
      expect(saved[zeroKey]).toBe(0)
      expect(saved[adjacentKey]).toBe(50)
      const allTargets = [
        saved.targetStocks,
        saved.targetBonds,
        saved.targetCash,
        saved.targetCommodities,
        saved.targetCrypto,
        saved.targetRealEstate,
        saved.targetOther,
      ]
      expect(allTargets.reduce((sum, value) => sum + value, 0)).toBe(100)
      expect(allTargets.every((value) => value >= 0 && value <= 100)).toBe(true)
    }
  )

  it("allows editing new asset class targets and normalizing to 100%", async () => {
    const { onSave } = renderPanel()
    fireEvent.click(screen.getByTitle("设置"))

    fireEvent.change(screen.getByLabelText("加密货币目标占比"), { target: { value: "20" } })
    fireEvent.change(screen.getByLabelText("房地产/REITs目标占比"), { target: { value: "10" } })
    fireEvent.change(screen.getByLabelText("其他目标占比"), { target: { value: "10" } })

    expect(screen.getByText(/合计 140%/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "归一化为 100%" }))
    expect(screen.getByText("合计 100%")).toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "保存" }))
    await waitFor(() => expect(onSave).toHaveBeenCalledOnce())
    const saved = vi.mocked(onSave).mock.calls[0][0]
    expect(saved.targetCrypto).toBeGreaterThan(0)
    expect(saved.targetRealEstate).toBeGreaterThan(0)
    expect(saved.targetOther).toBeGreaterThan(0)
    expect(
      saved.targetStocks +
        saved.targetBonds +
        saved.targetCash +
        saved.targetCommodities +
        saved.targetCrypto +
        saved.targetRealEstate +
        saved.targetOther
    ).toBe(100)
  })

  it("renders associated asset name labels and degrades narrow stacked-bar labels", async () => {
    renderPanel({
      settings: {
        ...DEFAULT_SETTINGS,
        targetStocks: 21,
        targetBonds: 26,
        targetCash: 0,
        targetCommodities: 16,
        targetCrypto: 18,
        targetRealEstate: 19,
        targetOther: 0,
      },
    })
    fireEvent.click(screen.getByTitle("设置"))
    await waitFor(() => {
      expect(api.fetchSnapshotStatus).toHaveBeenCalledOnce()
      expect(api.fetchMarketSources).toHaveBeenCalledOnce()
    })

    const expectedNames = ["股票", "债券", "现金", "商品", "加密货币", "房地产/REITs", "其他"]
    for (const name of expectedNames) {
      const input = screen.getByLabelText(`${name}目标占比`)
      const label = screen.getByText(name).closest("label")
      expect(label).not.toBeNull()
      expect(input.id).not.toBe("")
      expect(label).toHaveAttribute("for", input.id)
    }

    expect(screen.getByTitle("股票 21%")).toHaveTextContent("股票 21%")
    expect(screen.getByTitle("债券 26%")).toHaveTextContent("债券 26%")
    expect(screen.getByTitle("商品 16%")).toHaveTextContent("商品 16%")

    const cryptoSegment = screen.getByTitle("加密货币 18%")
    expect(cryptoSegment).toHaveTextContent("18%")
    expect(cryptoSegment).not.toHaveTextContent("加密货币 18%")

    const realEstateSegment = screen.getByTitle("房地产/REITs 19%")
    expect(realEstateSegment).toHaveTextContent("19%")
    expect(realEstateSegment).not.toHaveTextContent("房地产/REITs 19%")
  })

  it("allows recovering from 100% allocation by dragging back", async () => {
    const { baseElement, onSave } = renderPanel({
      settings: {
        ...DEFAULT_SETTINGS,
        targetStocks: 100,
        targetBonds: 0,
        targetCash: 0,
        targetCommodities: 0,
      },
    })
    fireEvent.click(screen.getByTitle("设置"))

    const handles = baseElement.querySelectorAll<HTMLElement>(".cursor-col-resize")
    const handle0 = handles[0]
    const bar = handle0.parentElement?.parentElement
    expect(handle0).toBeDefined()
    expect(bar).not.toBeNull()

    Object.defineProperty(handle0, "setPointerCapture", { value: vi.fn() })
    vi.spyOn(bar as HTMLElement, "getBoundingClientRect").mockReturnValue({
      width: 200,
      height: 40,
      top: 0,
      right: 200,
      bottom: 40,
      left: 0,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    })

    // Drag handle0 left by 100px to reduce stocks from 100% by 50%
    fireEvent.pointerDown(handle0, { clientX: 150, pointerId: 1 })
    fireEvent.pointerMove(window, { clientX: 50, pointerId: 1 })
    fireEvent.pointerUp(window, { pointerId: 1 })

    fireEvent.click(screen.getByRole("button", { name: "保存" }))
    await waitFor(() => expect(onSave).toHaveBeenCalledOnce())
    const saved = vi.mocked(onSave).mock.calls[0][0]
    expect(saved.targetStocks).toBeLessThan(100)
    expect(saved.targetStocks).toBeGreaterThan(0)
    expect(saved.targetBonds).toBeGreaterThan(0)
    expect(saved.targetStocks + saved.targetBonds).toBe(100)
  })

  it("handles null rpOrigins and does not overwrite failed WebAuthn or market source configs", async () => {
    vi.mocked(api.fetchWebAuthnConfig).mockResolvedValue({
      enabled: true,
      rpid: "example.com",
      rpOrigins: null as unknown as string[],
    })
    vi.mocked(api.fetchMarketSources).mockRejectedValue(new Error("failed to load"))

    renderPanel({ role: "admin" })
    fireEvent.click(screen.getByTitle("设置"))
    fireEvent.click(screen.getByRole("tab", { name: "系统设置" }))
    await waitFor(() => expect(screen.getByDisplayValue("example.com")).toBeInTheDocument())

    fireEvent.click(screen.getByRole("button", { name: "保存" }))
    await waitFor(() => expect(showToast).toHaveBeenCalledWith("设置保存成功", "success"))

    expect(api.updateWebAuthnConfig).toHaveBeenCalledWith({
      enabled: true,
      rpid: "example.com",
      rpOrigins: [],
    })
    expect(api.updateMarketSources).not.toHaveBeenCalled()
  })

  it("skips updateWebAuthnConfig when fetchWebAuthnConfig fails", async () => {
    vi.mocked(api.fetchWebAuthnConfig).mockRejectedValue(new Error("network error"))

    renderPanel({ role: "admin" })
    fireEvent.click(screen.getByTitle("设置"))
    fireEvent.click(screen.getByRole("button", { name: "保存" }))

    await waitFor(() => expect(showToast).toHaveBeenCalledWith("设置保存成功", "success"))
    expect(api.updateWebAuthnConfig).not.toHaveBeenCalled()
  })

  it("portals the settings dialog to document.body so header backdrop filters cannot clip it", async () => {
    const { container } = renderPanel()
    fireEvent.click(screen.getByTitle("设置"))

    const dialog = screen.getByRole("dialog", { name: "设置" })
    expect(container.contains(dialog)).toBe(false)
    expect(dialog.parentElement?.parentElement).toBe(document.body)
    await waitFor(() => expect(api.fetchMarketSources).toHaveBeenCalledOnce())
  })

  it("locks body scroll while open and restores it on close", async () => {
    document.body.style.overflow = "auto"
    renderPanel()
    fireEvent.click(screen.getByTitle("设置"))
    expect(document.body.style.overflow).toBe("hidden")

    await waitFor(() => expect(api.fetchMarketSources).toHaveBeenCalledOnce())
    fireEvent.click(screen.getByRole("button", { name: "取消" }))
    expect(document.body.style.overflow).toBe("auto")
    document.body.style.overflow = ""
  })

  it("configures scheduled auto snapshots and displays schedule status", async () => {
    vi.mocked(api.fetchSnapshotStatus).mockResolvedValue({
      enabled: true,
      frequency: "daily",
      nextRunAt: "2026-06-15T13:00:00Z",
      lastRunAt: "2026-06-14T13:00:00Z",
      running: false,
    })

    const { onSave } = renderPanel()
    fireEvent.click(screen.getByTitle("设置"))
    fireEvent.click(screen.getByRole("button", { name: "快照" }))

    await waitFor(() => expect(screen.getByText("已启用")).toBeInTheDocument())
    expect(screen.getByText("调度状态")).toBeInTheDocument()

    // Switch to weekly and select Wednesday
    fireEvent.click(screen.getByRole("button", { name: "每周" }))
    expect(screen.getByText("执行星期")).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "周三" }))

    // Switch to monthly and pick day 15
    fireEvent.click(screen.getByRole("button", { name: "每月" }))
    fireEvent.change(screen.getByLabelText("执行日期"), { target: { value: "15" } })

    // Switch time preset & disable syncBefore
    fireEvent.click(screen.getByRole("button", { name: "16:30 港股收盘" }))
    const syncSwitch = screen.getByRole("switch", { name: "快照前自动同步行情" })
    expect(syncSwitch).toHaveAttribute("aria-checked", "true")
    fireEvent.click(syncSwitch)
    expect(syncSwitch).toHaveAttribute("aria-checked", "false")

    expect(screen.getByText(/保存设置后生效/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "保存" }))
    await waitFor(() => expect(showToast).toHaveBeenCalledWith("设置保存成功", "success"))
    expect(onSave).toHaveBeenCalledWith(
      expect.objectContaining({
        snapshotFrequency: "monthly",
        snapshotWeekday: 3,
        snapshotDayOfMonth: 15,
        snapshotTime: "16:30",
        snapshotSyncBefore: false,
      })
    )
  })

  it("exports portfolio CSV, downloads template, previews and commits holdings CSV import", async () => {
    vi.mocked(api.downloadPortfolioCSV).mockResolvedValue(undefined)
    vi.mocked(api.downloadHoldingsCSVTemplate).mockResolvedValue(undefined)
    vi.mocked(api.importHoldingsCSV)
      .mockResolvedValueOnce({
        dryRun: true,
        totalRows: 1,
        validRows: 1,
        createCount: 1,
        mergeCount: 0,
        errorCount: 0,
        newAccounts: ["券商A"],
        rows: [
          {
            rowNumber: 2,
            action: "create",
            symbol: "AAPL",
            name: "Apple",
            assetId: "stocks",
            market: "US",
            accountName: "券商A",
            shares: "10",
            costPrice: "150",
            cost: "1500",
            price: "180",
            value: "1800",
            currency: "USD",
            fee: "0",
            date: "2026-12-23",
          },
        ],
      })
      .mockResolvedValueOnce({
        dryRun: false,
        totalRows: 1,
        validRows: 1,
        createCount: 1,
        mergeCount: 0,
        errorCount: 0,
        newAccounts: ["券商A"],
        rows: [
          {
            rowNumber: 2,
            action: "create",
            symbol: "AAPL",
            name: "Apple",
            assetId: "stocks",
            market: "US",
            accountName: "券商A",
            shares: "10",
            costPrice: "150",
            cost: "1500",
            price: "180",
            value: "1800",
            currency: "USD",
            fee: "0",
            date: "2026-12-23",
          },
        ],
      })

    const { onDataChanged } = renderPanel()
    fireEvent.click(screen.getByTitle("设置"))
    fireEvent.click(screen.getByRole("button", { name: "导入导出" }))

    fireEvent.click(screen.getByRole("button", { name: /持仓明细/ }))
    await waitFor(() =>
      expect(api.downloadPortfolioCSV).toHaveBeenCalledWith("portfolio-1", "holdings")
    )

    fireEvent.click(screen.getByRole("button", { name: "下载模板" }))
    await waitFor(() => expect(api.downloadHoldingsCSVTemplate).toHaveBeenCalledWith("portfolio-1"))

    const csvFile = new File(["symbol,name,shares\nAAPL,Apple,10\n"], "holdings.csv", {
      type: "text/csv",
    })
    Object.defineProperty(csvFile, "text", {
      value: () => Promise.resolve("symbol,name,shares\nAAPL,Apple,10\n"),
    })
    const input = screen.getByLabelText("选择持仓 CSV 文件")
    fireEvent.change(input, { target: { files: [csvFile] } })

    await waitFor(() =>
      expect(api.importHoldingsCSV).toHaveBeenCalledWith("portfolio-1", {
        csv: "symbol,name,shares\nAAPL,Apple,10\n",
        dryRun: true,
        autoCreateAccounts: true,
      })
    )
    expect(screen.getByText("新增 1")).toBeInTheDocument()
    expect(screen.getByText("券商A")).toBeInTheDocument()
    expect(screen.getByText("AAPL")).toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "确认导入" }))
    await waitFor(() =>
      expect(api.importHoldingsCSV).toHaveBeenLastCalledWith("portfolio-1", {
        csv: "symbol,name,shares\nAAPL,Apple,10\n",
        dryRun: false,
        autoCreateAccounts: true,
      })
    )
    await waitFor(() => expect(onDataChanged).toHaveBeenCalledOnce())
    expect(showToast).toHaveBeenCalledWith("导入成功：新增 1 项，合并 0 项", "success")
  })

  it("downloads full backup and confirms destructive replace restore", async () => {
    vi.mocked(api.downloadBackup).mockResolvedValue(undefined)
    const previewResult = {
      dryRun: true,
      mode: "merge" as const,
      metadata: {
        formatVersion: 1,
        app: "portfolio-management",
        exportedAt: "2026-12-23T08:00:00Z",
        username: "tester",
        includesSecrets: false,
      },
      counts: {
        portfolios: 2,
        accounts: 3,
        holdings: 5,
        holdingLots: 8,
        dividends: 1,
        availableFunds: 2,
        fundTransactions: 4,
        records: 10,
        settings: 12,
      },
      warnings: ["未包含通知密钥"],
    }
    vi.mocked(api.restoreBackup)
      .mockResolvedValueOnce(previewResult)
      .mockResolvedValueOnce({ ...previewResult, mode: "replace" })
      .mockResolvedValueOnce({ ...previewResult, mode: "replace", dryRun: false })

    const { onDataChanged } = renderPanel()
    fireEvent.click(screen.getByTitle("设置"))
    fireEvent.click(screen.getByRole("tab", { name: "用户设置" }))
    fireEvent.click(screen.getByRole("button", { name: "备份恢复" }))

    fireEvent.click(screen.getByRole("button", { name: "下载完整备份 (.json)" }))
    await waitFor(() => expect(api.downloadBackup).toHaveBeenCalledWith(false))

    fireEvent.click(screen.getByLabelText("包含通知密钥（Telegram Bot Token / Bark Device Key）"))
    fireEvent.click(screen.getByRole("button", { name: "下载完整备份 (.json)" }))
    await waitFor(() => expect(api.downloadBackup).toHaveBeenLastCalledWith(true))

    const backupObj = { metadata: { formatVersion: 1 }, data: { portfolios: [] } }
    const backupFile = new File([JSON.stringify(backupObj)], "backup.json", {
      type: "application/json",
    })
    Object.defineProperty(backupFile, "text", {
      value: () => Promise.resolve(JSON.stringify(backupObj)),
    })
    fireEvent.change(screen.getByLabelText("选择备份 JSON 文件"), {
      target: { files: [backupFile] },
    })

    await waitFor(() =>
      expect(api.restoreBackup).toHaveBeenCalledWith({
        mode: "merge",
        dryRun: true,
        backup: backupObj,
      })
    )
    expect(screen.getByText("备份预览")).toBeInTheDocument()
    expect(screen.getByText("• 未包含通知密钥")).toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "覆盖恢复" }))
    await waitFor(() =>
      expect(api.restoreBackup).toHaveBeenLastCalledWith({
        mode: "replace",
        dryRun: true,
        backup: backupObj,
      })
    )

    fireEvent.click(screen.getByRole("button", { name: "执行恢复" }))
    expect(screen.getByRole("dialog", { name: "确认覆盖恢复" })).toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "确认" }))
    await waitFor(() =>
      expect(api.restoreBackup).toHaveBeenLastCalledWith({
        mode: "replace",
        dryRun: false,
        backup: backupObj,
      })
    )
    await waitFor(() => expect(onDataChanged).toHaveBeenCalledOnce())
    await waitFor(() =>
      expect(screen.queryByRole("dialog", { name: "设置" })).not.toBeInTheDocument()
    )
    expect(showToast).toHaveBeenCalledWith("覆盖恢复完成：已还原 2 个组合、5 项持仓", "success")
  })
})
