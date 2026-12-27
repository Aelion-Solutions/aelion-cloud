/**
 * Aelion Vantage — Unified UI Framework Public Barrel (`@/ui`)
 */

/* Primitives */
export {
  ActionButton,
  type ActionButtonProps,
  type ActionButtonSize,
  type ActionButtonVariant,
} from './primitives/action-button'

export {
  Avatar,
  AvatarFallback,
  AvatarImage,
} from './primitives/avatar'

export {
  CheckboxControl,
  type CheckboxControlProps,
} from './primitives/checkbox-control'

export {
  Divider,
  type DividerProps,
} from './primitives/divider'

export {
  Field,
  TextAreaField,
  type FieldProps,
  type TextAreaFieldProps,
} from './primitives/field'

export {
  InputOTP,
  InputOTPGroup,
  InputOTPSeparator,
  InputOTPSlot,
} from './primitives/otp-input'

export {
  Keycap,
  type KeycapProps,
} from './primitives/keycap'

export {
  PLAYER_HEAD_SIZES,
  PlayerHead,
  getDefaultSkinModel,
  getFallbackPlayerHeadDataUri,
  normalizePlayerUsername,
  normalizePlayerUuid,
  type PlayerHeadProps,
  type PlayerHeadSize,
} from './primitives/player-head'

export {
  ResourceSlider,
  type ResourceSliderPreset,
  type ResourceSliderProps,
} from './primitives/resource-slider'

export {
  SelectField,
  type SelectFieldProps,
  type SelectOption,
} from './primitives/select-field'

export {
  Sightline,
  type SightlineOrientation,
  type SightlineProps,
  type SightlineTone,
} from './primitives/sightline'

export {
  StatusMark,
  type StatusMarkProps,
  type StatusMarkVariant,
  type StatusTone,
} from './primitives/status-mark'

export {
  SwitchControl,
  type SwitchControlProps,
} from './primitives/switch-control'

export {
  Tag,
  type TagProps,
  type TagTone,
} from './primitives/tag'

export {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
  VantageTooltip,
  type VantageTooltipProps,
} from './primitives/tooltip'

export {
  VantageIcon,
  type VantageIconProps,
  type VantageIconSize,
  type VantageIconTone,
} from './primitives/vantage-icon'

export {
  ViewModeToggle,
  useViewMode,
  type ViewMode,
  type ViewModeToggleProps,
} from './primitives/view-mode-toggle'

/* Deck (Split-Horizon Shell & Chrome) */
export {
  ContextRailSlot,
  VantageDeck,
  VantageDeckProvider,
  useContextRail,
  type VantageDeckProps,
} from './deck/vantage-deck'

export {
  HorizonBar,
  type HorizonBarProps,
  type HorizonNavItem,
} from './deck/horizon-bar'

export {
  MobileDock,
  type MobileDockItem,
  type MobileDockProps,
} from './deck/mobile-dock'

export {
  MobileNavSheet,
  type MobileNavSheetItem,
  type MobileNavSheetProps,
  type MobileNavSheetSection,
} from './deck/mobile-nav-sheet'

export {
  ContextRail,
  type ContextRailItem,
  type ContextRailItemStatus,
  type ContextRailProps,
  type ContextRailSection,
} from './deck/context-rail'

export {
  VigilCapsule,
  type VigilCapsuleProps,
} from './deck/vigil-capsule'

export {
  PageBand,
  type PageBandBreadcrumb,
  type PageBandProps,
} from './deck/page-band'

export {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandPlayerItem,
  CommandSeparator,
  CommandShortcut,
  type CommandDialogProps,
  type CommandPlayerItemProps,
} from './deck/command-dialog'

/* Data Visualization & Operational Ledgers */
export {
  TelemetryStage,
  type TelemetryMetricTab,
  type TelemetryPoint,
  type TelemetryStageProps,
  type TelemetryStatItem,
} from './data/telemetry-stage'

export {
  AllocationLedger,
  type AllocationLedgerItem,
  type AllocationLedgerProps,
} from './data/allocation-ledger'

export {
  LedgerTable,
  type LedgerColumn,
  type LedgerRowStatus,
  type LedgerTableProps,
} from './data/ledger-table'

export {
  SplitDetail,
  type SplitDetailProps,
  type SplitDetailRatio,
} from './data/split-detail'

export {
  KeyValueRow,
  type KeyValueRowProps,
} from './data/key-value-row'

export {
  EmptyView,
  type EmptyViewProps,
} from './data/empty-view'

/* Live Console Instrument */
export {
  ConsoleViewport,
  type ConsoleConnectionState,
  type ConsoleLogLevel,
  type ConsoleLogLine,
  type ConsoleThemeMode,
  type ConsoleViewportProps,
} from './console/console-viewport'

export {
  ConsoleToolbar,
  type ConsoleLevelFilter,
  type ConsoleToolbarProps,
} from './console/console-toolbar'

export {
  ConsolePresenceStrip,
  type ConsolePresencePlayer,
  type ConsolePresenceStripProps,
} from './console/console-presence-strip'

export {
  ConsolePrompt,
  type ConsolePromptProps,
} from './console/console-prompt'

/* Overlays */
export {
  VantageModal,
  type VantageModalProps,
  type VantageModalSize,
} from './overlays/vantage-modal'

export {
  VantageDrawer,
  type VantageDrawerProps,
  type VantageDrawerSize,
} from './overlays/vantage-drawer'

export {
  ConfirmModal,
  type ConfirmModalMetaItem,
  type ConfirmModalProps,
} from './overlays/confirm-modal'

export {
  InlineToast,
  type InlineToastProps,
} from './overlays/inline-toast'

export {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from './overlays/dropdown-menu'

export {
  Popover,
  PopoverAnchor,
  PopoverContent,
  PopoverTrigger,
} from './overlays/popover'

/* Feedback */
export {
  VigilStrip,
  type VigilActionChip,
  type VigilPassiveNote,
  type VigilStripProps,
} from './feedback/vigil-strip'

export {
  InlineNotice,
  type InlineNoticeProps,
  type InlineNoticeTone,
} from './feedback/inline-notice'

export {
  ProgressMeter,
  type ProgressMeterProps,
  type ProgressMeterTone,
} from './feedback/progress-meter'

export {
  SkeletonBlock,
  type SkeletonBlockProps,
  type SkeletonRadius,
} from './feedback/skeleton-block'
