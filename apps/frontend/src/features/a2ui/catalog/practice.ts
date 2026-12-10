import { t } from '@/features/common/i18n'
import type { Catalog } from '../surface'
import A2uiButton from './components/A2uiButton.vue'
import A2uiCard from './components/A2uiCard.vue'
import A2uiColumn from './components/A2uiColumn.vue'
import A2uiDivider from './components/A2uiDivider.vue'
import A2uiRow from './components/A2uiRow.vue'
import A2uiText from './components/A2uiText.vue'
import A2uiTextField from './components/A2uiTextField.vue'
import AnswerFeedback from './components/AnswerFeedback.vue'
import PracticeQuestion from './components/PracticeQuestion.vue'
import PracticeStatus from './components/PracticeStatus.vue'
import PracticeSummary from './components/PracticeSummary.vue'

/** `crashr.xyz:practice/v1`: the basic components the practice surface uses, and its own four. */
export const practiceCatalog: Catalog = {
  Column: A2uiColumn,
  Row: A2uiRow,
  Card: A2uiCard,
  Text: A2uiText,
  Divider: A2uiDivider,
  Button: A2uiButton,
  TextField: A2uiTextField,
  PracticeQuestion,
  AnswerFeedback,
  PracticeStatus,
  PracticeSummary,
}

/** The app's words for the practice surface's `/labels/...` bindings, in the app's language. */
export const practiceLabels = (): Record<string, string> => ({ ...t.value.cv.practice.labels })
