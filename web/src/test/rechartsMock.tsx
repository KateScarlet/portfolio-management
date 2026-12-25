import type { ReactNode } from "react"

interface ContainerProps {
  children?: ReactNode
}

const renderChart = ({ children }: ContainerProps) => <svg>{children}</svg>
const renderGroup = ({ children }: ContainerProps) => <g>{children}</g>
const renderEmpty = () => null

export const ResponsiveContainer = ({ children }: ContainerProps) => (
  <div style={{ width: 800, height: 320 }}>{children}</div>
)
export const ComposedChart = renderChart
export const AreaChart = renderChart
export const LineChart = renderChart
export const PieChart = renderChart
export const Pie = renderGroup
export const Cell = renderEmpty
export const Area = renderEmpty
export const Line = renderEmpty
export const XAxis = renderEmpty
export const YAxis = renderEmpty
export const CartesianGrid = renderEmpty
export const Tooltip = renderEmpty
export const ReferenceLine = renderEmpty
