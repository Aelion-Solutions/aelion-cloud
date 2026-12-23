/**
 * Aelion Cloud System - Frontend Constants
 * 
 * This file re-exports project constants from @aelion/shared.
 * The single source of truth is spec/project.tsp (generated into @aelion/shared).
 * 
 * LEGAL NOTICE: Aelion Cloud System Community Edition is developed by Variiuz
 * and licensed under GNU AGPL-3.0-only (commercial licenses available separately).
 * See the repository LICENSE file.
 */

import {
  VERSION,
  VERSION_LABEL,
  BUILD_ID,
  PRODUCT_NAME,
  PRODUCT_NAME_SHORT,
  PRODUCT_TAGLINE,
  PRODUCT_DESCRIPTION,
  COMPANY,
  LICENSE,
  LEGAL_TEXTS,
  CREDITS,
  getCopyrightNotice,
  getVersionString,
} from '@aelion/shared'

// LEGACY ALIASES (for backward compatibility)
// These match the old export names so existing code doesn't break

/**
 * @deprecated Use COMPANY, LICENSE, LEGAL_TEXTS instead
 * Legacy alias for backward compatibility
 */
export const LEGAL_INFO = {
  productName: PRODUCT_NAME,
  productNameShort: PRODUCT_NAME_SHORT,
  tagline: PRODUCT_TAGLINE,
  company: COMPANY,
  license: LICENSE,
  getCopyrightNotice,
  disclaimer: LEGAL_TEXTS.disclaimer,
  trademarkNotice: LEGAL_TEXTS.trademarkNotice,
  distributionNotice: LEGAL_TEXTS.distributionNotice,
  warrantyDisclaimer: LEGAL_TEXTS.warrantyDisclaimer,
  liabilityLimitation: LEGAL_TEXTS.liabilityLimitation,
} as const

/**
 * @deprecated Use VERSION, VERSION_LABEL, getVersionString() instead
 * Legacy alias for backward compatibility
 */
export const VERSION_INFO = {
  version: VERSION,
  label: VERSION_LABEL,
  build: BUILD_ID,
  getVersionString,
} as const

/**
 * @deprecated Use CREDITS instead
 * Legacy alias for backward compatibility
 */
export const CREDITS_INFO = CREDITS
