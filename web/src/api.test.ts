import { describe, expect, it, vi } from "vite-plus/test"
import { testMarketSourcesStream } from "./api"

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

    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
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

    fetchMock.mockRestore()
  })
})
