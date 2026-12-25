import { afterEach, describe, expect, it, vi } from "vite-plus/test"
import { testMarketSourcesStream } from "./api"
import { downloadBlobResponse, request } from "./api/client"

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe("request", () => {
  it("sends credentials and JSON Content-Type header and parses JSON body", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })
    )

    const result = await request<{ ok: boolean }>("/api/ping")
    expect(result).toEqual({ ok: true })
    expect(fetchMock).toHaveBeenCalledWith("/api/ping", {
      headers: { "Content-Type": "application/json" },
      credentials: "include",
    })
  })

  it("returns undefined for 204 No Content", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response(null, { status: 204 }))

    const result = await request<void>("/api/item/1", { method: "DELETE" })
    expect(result).toBeUndefined()
  })

  it("extracts err.error from JSON error responses and falls back to statusText", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(JSON.stringify({ error: "未授权" }), {
        status: 401,
        statusText: "Unauthorized",
      })
    )
    await expect(request("/api/secret")).rejects.toThrow("未授权")

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response("upstream gateway error", {
        status: 502,
        statusText: "Bad Gateway",
      })
    )
    await expect(request("/api/secret")).rejects.toThrow("Bad Gateway")
  })
})

describe("downloadBlobResponse", () => {
  it("extracts UTF-8 Content-Disposition filename and falls back when absent", async () => {
    const createObjectURL = vi.fn().mockReturnValue("blob:mock-1")
    const revokeObjectURL = vi.fn()
    vi.stubGlobal("URL", { createObjectURL, revokeObjectURL })

    const createdAnchors: Array<{
      href: string
      download: string
      click: () => void
      remove: () => void
    }> = []
    const appendChild = vi.fn()
    vi.stubGlobal("document", {
      createElement: vi.fn(() => {
        const anchor = { href: "", download: "", click: vi.fn(), remove: vi.fn() }
        createdAnchors.push(anchor)
        return anchor
      }),
      body: { appendChild },
    })

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response("csv-data", {
        status: 200,
        headers: {
          "Content-Disposition": "attachment; filename*=UTF-8''%E6%8C%81%E4%BB%93.csv",
        },
      })
    )
    await downloadBlobResponse("/api/export", "fallback.csv")
    expect(createdAnchors[0].download).toBe("持仓.csv")
    expect(createdAnchors[0].href).toBe("blob:mock-1")
    expect(appendChild).toHaveBeenCalledWith(createdAnchors[0])
    expect(createdAnchors[0].click).toHaveBeenCalledOnce()
    expect(createdAnchors[0].remove).toHaveBeenCalledOnce()
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:mock-1")

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(new Response("csv-data", { status: 200 }))
    await downloadBlobResponse("/api/export", "fallback.csv")
    expect(createdAnchors[1].download).toBe("fallback.csv")
  })

  it("throws server error message on non-OK response", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(JSON.stringify({ error: "导出失败" }), {
        status: 500,
        statusText: "Internal Server Error",
      })
    )
    await expect(downloadBlobResponse("/api/export", "fallback.csv")).rejects.toThrow("导出失败")
  })
})

describe("testMarketSourcesStream", () => {
  it("invokes onComplete fallback when SSE stream ends without source-test-complete", async () => {
    const encoder = new TextEncoder()
    const stream = new ReadableStream({
      start(controller) {
        controller.enqueue(
          encoder.encode(
            `event: source-test-result\ndata: ${JSON.stringify({
              key: "sina-US",
              source: "sina",
              market: "US",
              result: { success: true, price: "100" },
            })}\n\n`
          )
        )
        controller.close()
      },
    })

    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(stream, {
        status: 200,
        headers: { "Content-Type": "text/event-stream" },
      })
    )

    const onResult = vi.fn()
    const onComplete = vi.fn()
    const onError = vi.fn()

    await testMarketSourcesStream({ US: ["sina"] }, { onResult, onComplete, onError })

    expect(onError).not.toHaveBeenCalled()
    expect(onResult).toHaveBeenCalledTimes(1)
    expect(onComplete).toHaveBeenCalledWith({ total: 1, success: 1, failed: 0 })
  })
})
