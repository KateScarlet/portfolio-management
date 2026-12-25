import type {
  MarketSourceConfig,
  SourceTestComplete,
  SourceTestResult,
  TestSourcesResult,
} from "../types"
import { BASE, request } from "./client"

export async function fetchPrice(
  symbol: string,
  market?: string
): Promise<{
  symbol: string
  name: string
  price: number
  originalPrice: number
  currency: string
  originalCurrency: string
  unit: string
}> {
  const params = market ? `?market=${market}` : ""
  return request(`/api/price/${encodeURIComponent(symbol)}${params}`)
}

export async function fetchExchangeRate(pair: string): Promise<{ rate: string }> {
  return request(`/api/exchange/${encodeURIComponent(pair)}`)
}

export async function fetchMarketSources(): Promise<MarketSourceConfig> {
  return request<MarketSourceConfig>("/api/settings/market-sources")
}

export async function updateMarketSources(
  config: Record<string, string[]>
): Promise<{ status: string }> {
  return request<{ status: string }>("/api/settings/market-sources", {
    method: "PUT",
    body: JSON.stringify(config),
  })
}

export async function testMarketSources(
  config: Record<string, string[]>
): Promise<TestSourcesResult> {
  return request<TestSourcesResult>("/api/settings/market-sources/test", {
    method: "POST",
    body: JSON.stringify(config),
  })
}

export interface SourceTestStreamOptions {
  onResult: (key: string, source: string, market: string, result: SourceTestResult) => void
  onComplete: (summary: SourceTestComplete) => void
  onError: (error: Error) => void
}

export async function testMarketSourcesStream(
  config: Record<string, string[]>,
  options: SourceTestStreamOptions
): Promise<void> {
  try {
    const res = await fetch(BASE + "/api/settings/market-sources/test", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "include",
      body: JSON.stringify(config),
    })

    if (!res.ok) {
      const err = await res.json().catch(() => ({ error: res.statusText }))
      options.onError(new Error(err.error || res.statusText))
      return
    }

    if (!res.body) {
      options.onError(new Error("响应流不可用"))
      return
    }

    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ""
    let eventType = ""
    let completed = false
    let totalCount = 0
    let successCount = 0
    let failCount = 0

    const processLines = (lines: string[]) => {
      for (const rawLine of lines) {
        const line = rawLine.replace(/\r$/, "")
        if (line === "") {
          eventType = ""
        } else if (line.startsWith("event:")) {
          eventType = line.slice(6).trim()
        } else if (line.startsWith("data:")) {
          const data = line.slice(5).trim()
          try {
            const parsed = JSON.parse(data)
            if (eventType === "source-test-result") {
              totalCount += 1
              if (parsed.result?.success) {
                successCount += 1
              } else {
                failCount += 1
              }
              options.onResult(parsed.key, parsed.source, parsed.market, parsed.result)
            } else if (eventType === "source-test-complete") {
              completed = true
              options.onComplete(parsed)
            }
          } catch {
            // skip malformed data
          }
        }
      }
    }

    while (true) {
      const { done, value } = await reader.read()
      if (done) break

      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split("\n")
      buffer = lines.pop() || ""
      processLines(lines)
    }

    buffer += decoder.decode()
    if (buffer.length > 0) {
      processLines(buffer.split("\n"))
    }
    if (!completed) {
      options.onComplete({ total: totalCount, success: successCount, failed: failCount })
    }
  } catch (err) {
    options.onError(err instanceof Error ? err : new Error(String(err)))
  }
}
