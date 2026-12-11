import MarkdownIt from 'markdown-it'
import katex from 'katex'
import DOMPurify from 'dompurify'
// 题面才需要 KaTeX 样式与字体，跟随 Markdown 组件进入按需分包，不再阻塞首屏。
import 'katex/dist/katex.min.css'

const md = new MarkdownIt({
  html: false,
  linkify: true,
  breaks: false,
})

const PLACEHOLDER = /OJMATHPLACEHOLDER(\d+)END/g

function renderMath(expression: string, displayMode: boolean): string {
  return katex.renderToString(expression.trim(), {
    displayMode,
    throwOnError: false,
    strict: 'ignore',
  })
}

/** 先抽取 $...$/$$...$$/\(...\)/\[...\]，避免 Markdown 误解析公式中的下划线与星号。 */
function stashMath(source: string): { text: string; math: string[] } {
  const math: string[] = []
  const stash = (expression: string, displayMode: boolean): string => {
    math.push(renderMath(expression, displayMode))
    return `OJMATHPLACEHOLDER${math.length - 1}END`
  }

  let text = source
  text = text.replace(/\$\$([\s\S]+?)\$\$/g, (_match, expression: string) => stash(expression, true))
  text = text.replace(/\\\[([\s\S]+?)\\\]/g, (_match, expression: string) => stash(expression, true))
  text = text.replace(/\\\(([\s\S]+?)\\\)/g, (_match, expression: string) => stash(expression, false))
  text = text.replace(/(^|[^\\$])\$([^$\n]+?)\$/g, (_match, prefix: string, expression: string) => {
    return `${prefix}${stash(expression, false)}`
  })
  return { text, math }
}

/** 题面 Markdown + KaTeX 渲染，输出前统一做 XSS 清洗。 */
export function renderMarkdown(source?: string | null): string {
  const raw = source ?? ''
  if (!raw.trim()) return ''
  const { text, math } = stashMath(raw)
  const html = md.render(text).replace(PLACEHOLDER, (_match, index: string) => {
    return math[Number(index)] ?? ''
  })
  return DOMPurify.sanitize(html)
}
