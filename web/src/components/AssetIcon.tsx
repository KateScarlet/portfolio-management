import { ASSET_DEFINITIONS, AssetId } from "../types"

export default function AssetIcon({ assetId, size = 16 }: { assetId: AssetId; size?: number }) {
  const def = ASSET_DEFINITIONS[assetId]
  const Icon = def.icon
  return (
    <div
      className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-lg ${assetId === "cash" ? "border border-[#D5DAE3] text-[#4B5262]" : "text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.18)]"}`}
      style={{ backgroundColor: def.color }}
    >
      <Icon size={size} strokeWidth={2} />
    </div>
  )
}
