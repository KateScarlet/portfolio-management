import { Component, type ReactNode } from "react"
import { AlertTriangle } from "lucide-react"
import { cn } from "../utils"
import { BTN_PRIMARY, CARD_CLASS } from "./ui/styles"

interface Props {
  children: ReactNode
}

interface State {
  hasError: boolean
  error: Error | null
}

export default class ErrorBoundary extends Component<Props, State> {
  constructor(props: Props) {
    super(props)
    this.state = { hasError: false, error: null }
  }

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, error }
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="flex min-h-screen items-center justify-center bg-[#F4F5F7] p-6">
          <div className={cn(CARD_CLASS, "w-full max-w-md p-8 text-center")}>
            <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-2xl bg-red-50 text-red-600">
              <AlertTriangle className="h-6 w-6" />
            </div>
            <h1 className="mb-2 text-lg font-semibold tracking-tight text-[#14161A]">
              应用出现错误
            </h1>
            <p className="mb-6 text-sm leading-6 text-[#767E8F]">
              {this.state.error?.message || "发生了未知错误"}
            </p>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className={cn(BTN_PRIMARY, "px-5")}
            >
              刷新页面
            </button>
          </div>
        </div>
      )
    }

    return this.props.children
  }
}
