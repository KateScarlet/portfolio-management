import type { AccountSyncStatus, PortfolioRecord } from "../types"

export interface SSEEvent {
  type: string
  portfolioId: string
  data: unknown
  timestamp: string
}

export interface SyncStartedData {
  portfolioId: string
}

export interface SyncCompletedData {
  portfolioId: string
  lastSyncAt: string
  syncedCount: number
  failedCount: number
}

export interface SyncFailedData {
  portfolioId: string
  error: string
}

export interface HoldingUpdate {
  holdingId?: string
  symbol: string
  market?: string
  currency?: string
  price: string
  value: string
}

export interface PriceUpdatedData {
  portfolioId: string
  holdings: HoldingUpdate[]
}

export interface SnapshotCreatedData {
  record: PortfolioRecord
  nextRunAt?: string
}

export interface SnapshotFailedData {
  error: string
  nextRunAt?: string
}

export interface AccountSyncUpdatedData {
  accountId: string
  status: AccountSyncStatus
  lastSyncedAt?: string
  lastError?: string
  created?: number
  updated?: number
  cleared?: number
}
