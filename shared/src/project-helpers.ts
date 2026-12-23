/**
 * Helper functions and derived legal text for project metadata.
 * Constants live in generated shared/src/project.ts (from spec/project.tsp).
 */

import {
  BUILD_ID,
  COMPANY,
  CREDITS,
  DEFAULT_COLORS,
  DEFAULT_SECURITY,
  DEFAULT_SERVER,
  DEFAULT_UI,
  LICENSE,
  PACKAGE_NAME,
  PRODUCT_DESCRIPTION,
  PRODUCT_NAME,
  PRODUCT_NAME_SHORT,
  PRODUCT_SLOGAN,
  PRODUCT_TAGLINE,
  PRODUCT_TAGLINE_MARKETING,
  VERSION,
  VERSION_LABEL,
} from "./project.js";

// =============================================================================
// LEGAL TEXTS
// =============================================================================

export const LEGAL_TEXTS = {
  disclaimer: `${PRODUCT_NAME} Community Edition is open-source software developed by ${COMPANY.name} and licensed under the GNU Affero General Public License v3.0 (AGPL-3.0-only). Commercial licenses for proprietary modifications or hosting deployments are available separately (see LICENSE).`,

  trademarkNotice: `${PRODUCT_NAME_SHORT} and the Aelion logo are trademarks of ${COMPANY.name}. All other trademarks are the property of their respective owners.`,

  distributionNotice:
    "This software is distributed under the GNU Affero General Public License v3.0 (AGPL-3.0-only), or under a separate commercial license granted by Aelion Solutions. Modified versions made available over a network must disclose corresponding source code under AGPL-3.0 unless covered by a commercial license.",

  warrantyDisclaimer: `THIS SOFTWARE IS PROVIDED "AS IS" WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL ${COMPANY.name.toUpperCase()} BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.`,

  liabilityLimitation: `TO THE MAXIMUM EXTENT PERMITTED BY APPLICABLE LAW, IN NO EVENT SHALL ${COMPANY.name.toUpperCase()} BE LIABLE FOR ANY SPECIAL, INCIDENTAL, INDIRECT, OR CONSEQUENTIAL DAMAGES WHATSOEVER (INCLUDING, WITHOUT LIMITATION, DAMAGES FOR LOSS OF BUSINESS PROFITS, BUSINESS INTERRUPTION, LOSS OF BUSINESS INFORMATION, OR ANY OTHER PECUNIARY LOSS) ARISING OUT OF THE USE OF OR INABILITY TO USE THE SOFTWARE.`,
} as const;

// =============================================================================
// HELPER FUNCTIONS
// =============================================================================

export function getCopyrightNotice(): string {
  const year = new Date().getFullYear();
  return `${PRODUCT_NAME_SHORT} © ${year} ${COMPANY.name}. All rights reserved.`;
}

export function getVersionString(): string {
  return VERSION_LABEL ? `v${VERSION} ${VERSION_LABEL}` : `v${VERSION}`;
}

export function getFullVersionString(): string {
  const base = getVersionString();
  return BUILD_ID !== "dev" ? `${base} (${BUILD_ID})` : base;
}

// =============================================================================
// AGGREGATED EXPORTS (for convenience)
// =============================================================================

export const PROJECT = {
  version: VERSION,
  versionLabel: VERSION_LABEL,
  buildId: BUILD_ID,
  name: PRODUCT_NAME,
  nameShort: PRODUCT_NAME_SHORT,
  tagline: PRODUCT_TAGLINE,
  slogan: PRODUCT_SLOGAN,
  taglineMarketing: PRODUCT_TAGLINE_MARKETING,
  description: PRODUCT_DESCRIPTION,
  packageName: PACKAGE_NAME,
  company: COMPANY,
  license: LICENSE,
  legalTexts: LEGAL_TEXTS,
  credits: CREDITS,
  defaults: {
    colors: DEFAULT_COLORS,
    ui: DEFAULT_UI,
    security: DEFAULT_SECURITY,
    server: DEFAULT_SERVER,
  },
  getCopyrightNotice,
  getVersionString,
  getFullVersionString,
} as const;

export default PROJECT;
