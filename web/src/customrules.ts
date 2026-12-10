export interface Expression { all?: Expression[]; any?: Expression[]; not?: Expression; field?: string; op?: string; values?: string[]; header?: string; cookie_name?: string; negate?: boolean; value_syntax?: string; ignore_case?: boolean }
export interface CustomRule { id: string; revision: number; name: string; description: string; enabled: boolean; sites: string[]; mode: 'observe' | 'enforce'; action: 'pass' | 'block' | 'log' | 'skip' | 'redirect'; skip?: string[]; status: number; page_id: number; redirect?: string; expires_at: number; when: Expression }
export interface CustomIPList { id: string; name: string; ips: string[] }
export interface Ruleset { rules: CustomRule[]; lists: CustomIPList[] }
export interface IPSource { id: string; name: string; applied: boolean; count: number; group?: string; available?: boolean }
export const newID = () => 'r' + crypto.randomUUID().replaceAll('-', '').slice(0, 16)
export const blankExpression = (): Expression => ({ field: 'path', op: 'prefix', values: [] })
export const blankRule = (): CustomRule => ({ id: newID(), revision: 0, name: '', description: '', enabled: true, sites: [], mode: 'observe', action: 'log', status: 403, page_id: 0, expires_at: 0, when: blankExpression() })
export function expressionText(x: Expression): string {
 if (x.not) return `NOT (${expressionText(x.not)})`
 const children = x.all ?? x.any
 if (children) return '(' + children.map(expressionText).join(x.all ? ' AND ' : ' OR ') + ')'
 return `${x.field === 'header' ? x.header : x.field === 'cookie' ? 'cookie['+x.cookie_name+']' : x.field} ${x.negate?'NOT ':''}${x.op} ${(x.values ?? []).map(v => x.value_syntax==='cloudflare'?v:JSON.stringify(v)).join(', ')}`
}
