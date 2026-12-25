// Made by "make types" from the Go code. Do not edit.

/** A number as a form sends it: typed text, a number or nothing. */
export type NumberInput = number | string | null;

export type AuthMode = 'open' | 'password' | 'own' | 'host' | 'demo';

export type DocumentType = 'receipt' | 'issue' | 'transfer' | 'count' | 'supplier_return';

export type Status = 'draft' | 'completed' | 'cancelled';

export interface App {
  modules: string[];
  accounts: boolean;
  brand: Brand;
  labels: Labels;
  currency: Currency;
  quantityDecimals: number;
  utcOffsetMinutes: number;
  units: string[];
  numbering: Record<string, string>;
  issueReasons: Option[];
  paymentMethods: string[];
  itemFields: Option[];
  allowNegativeStock: boolean;
  company: Company;
  layout: string;
  customerGroups: Group[];
  walkInCustomer: string;
  categoryIcons: Record<string, string>;
  salespeople: string[];
  channels: string[];
  returnReasons: string[];
  failedDeliveryReason: string;
  carriers: string[];
  priceRounding: number;
  taxRates: number[];
  defaultTaxRate: number;
  defaultTermDays: number;
  quoteValidDays: number;
  quoteTerms: string;
  creditLimit: string;
  showProfit: boolean;
  warehousePages: boolean;
  saleIssueReason: string;
  transferMethod: string;
  transfer: Transfer;
  shifts: string;
  salesPages: boolean;
  pos: boolean;
  pipeline: Stage[];
  sources: string[];
  lostReasons: string[];
  outcomes: string[];
  tags: string[];
  sleepDays: number;
  carePlans: CarePlan[];
  templates: Template[];
  intake: Intake;
  vehicleTypes: VehicleType[];
  makes: Make[];
  bays: string[];
  technicians: string[];
  advisers: string[];
  commission: number;
  origins: string[];
  repairIssueReason: string;
  remindDays: number;
  openFrom: number;
  openTo: number;
  deliverTerms: string;
  booking: Booking;
  demo: DemoFlags;
  roles: Option[];
  auth: Auth;
  user: Person | null;
  backups: boolean;
  staff: string[];
  people: Carer[];
  seesAll: boolean;
  version: string;
}

export interface IDReply {
  id: string;
}

export interface DoneReply {
  ok: boolean;
}

export interface ErrorReply {
  error: string;
  need?: string;
  twin?: string;
}

export interface WarehouseInput {
  code?: string;
  name: string;
  address?: string;
  active?: boolean;
}

export interface WarehouseView {
  id: string;
  code: string;
  name: string;
  address: string;
  active: boolean;
  stock_value: number;
  sku_count: number;
}

export interface ItemInput {
  code?: string;
  name: string;
  unit: string;
  category?: string;
  barcode?: string;
  cost?: NumberInput;
  price?: NumberInput;
  min_stock?: NumberInput;
  fields?: Record<string, unknown>;
  note?: string;
  active?: boolean;
}

export interface PictureInput {
  data: string;
}

export interface ItemView {
  id: string;
  code: string;
  name: string;
  unit: string;
  barcode: string;
  cost: number;
  price: number;
  min_stock: number;
  fields: Record<string, string>;
  note: string;
  active: boolean;
  category: string | null;
  on_hand: number;
  image?: string;
}

export interface ItemDetail {
  id: string;
  code: string;
  name: string;
  unit: string;
  barcode: string;
  cost: number;
  price: number;
  min_stock: number;
  fields: Record<string, string>;
  note: string;
  active: boolean;
  category: string | null;
  on_hand: number;
  image?: string;
  balances: Balance[];
  ledger: LedgerEntry[];
}

export interface StockRow {
  id: string;
  code: string;
  name: string;
  unit: string;
  cost: number;
  price: number;
  min_stock: number;
  category: string | null;
  qty: number;
  value: number;
  low: boolean;
  per_warehouse: Record<string, number>;
  image?: string;
}

export interface DocumentInput {
  type?: DocumentType;
  warehouse_id: string;
  to_warehouse_id?: string;
  supplier_id?: string;
  reason?: string;
  note?: string;
  ref?: string;
  occurred_at?: string;
  discount?: NumberInput;
  paid?: NumberInput;
  lines: LineInput[];
  complete?: boolean;
}

export interface DocumentRow {
  id: string;
  type: DocumentType;
  number: string;
  status: Status;
  reason: string;
  note: string;
  ref: string;
  occurred_at: string;
  total: number;
  paid: number;
  warehouse_name: string;
  to_warehouse_name: string | null;
  supplier_name: string | null;
  line_count: number;
  total_qty: number;
}

export interface DocumentView {
  id: string;
  type: DocumentType;
  number: string;
  status: Status;
  warehouse_id: string;
  to_warehouse_id: string | null;
  supplier_id: string | null;
  reason: string;
  note: string;
  ref: string;
  occurred_at: string;
  subtotal: number;
  discount: number;
  total: number;
  paid: number;
  created_at: string;
  completed_at: string | null;
  cancelled_at: string | null;
  warehouse_name: string;
  to_warehouse_name: string | null;
  supplier_name: string | null;
  supplier_code: string | null;
  lines: DocumentLine[];
}

export interface Overview {
  stock_value: number;
  stock_qty: number;
  sku_total: number;
  sku_low: number;
  sku_out: number;
  payable: number;
  drafts: number;
  flows: Flow[];
  top: TopItem[];
  low: StockRow[];
  recent: DocumentRow[];
  warehouses: WarehouseView[];
}

export interface SupplierInput {
  code?: string;
  name: string;
  contact?: string;
  phone?: string;
  email?: string;
  tax_code?: string;
  address?: string;
  note?: string;
  opening_payable?: NumberInput;
  active?: boolean;
}

export interface SupplierView {
  id: string;
  code: string;
  name: string;
  contact: string;
  phone: string;
  email: string;
  tax_code: string;
  address: string;
  note: string;
  opening_payable: number;
  active: boolean;
  created_at: string;
  payable: number;
  purchased: number;
  last_activity: string | null;
}

export interface SupplierDetail {
  id: string;
  code: string;
  name: string;
  contact: string;
  phone: string;
  email: string;
  tax_code: string;
  address: string;
  note: string;
  opening_payable: number;
  active: boolean;
  created_at: string;
  payable: number;
  purchased: number;
  last_activity: string | null;
  documents: DocumentRow[];
  payments: PaymentView[];
}

export interface PaymentInput {
  amount: NumberInput;
  method?: string;
  note?: string;
}

export interface PaymentView {
  id: string;
  supplier_id: string;
  document_id: string | null;
  amount: number;
  method: string;
  note: string;
  occurred_at: string;
  cancelled: boolean;
  number: string | null;
}

export interface UserInput {
  username?: string;
  name?: string;
  role?: string;
  active?: boolean;
  password?: string;
}

export interface UsersView {
  roles: Role[];
  permissions: Option[];
  users: AccessUser[];
}

export interface RolesInput {
  roles: RoleInput[];
}

export interface AuditView {
  rows: AccessEntry[];
  count: number;
  users: string[];
}

export interface SetupInput {
  code: string;
  shop: string;
  name: string;
  username: string;
  password: string;
}

export interface BackupCopy {
  name: string;
  size: number;
  at: string;
}

export interface Brand {
  name: string;
  tagline: string;
  accent: string;
  logo: string;
}

export interface Labels {
  item: string;
  itemShort: string;
  warehouse: string;
  supplier: string;
  customer: string;
  quote: string;
  order: string;
  invoice: string;
  return: string;
  shipment: string;
  priceBook: string;
  fee: string;
  deal: string;
  task: string;
  job: string;
}

export interface Currency {
  code: string;
  symbol: string;
  decimals: number;
}

export interface Option {
  id: string;
  label: string;
}

export interface Company {
  name: string;
  address: string;
  phone: string;
  taxCode: string;
  bank: string;
}

export interface Group {
  id: string;
  label: string;
  discount: number;
}

export interface Transfer {
  bin: string;
  account: string;
  name: string;
}

export interface Stage {
  id: string;
  label: string;
  chance: number;
  days: number;
  auto: string;
}

export interface CarePlan {
  id: string;
  label: string;
  when: string;
  steps: CareStep[];
}

export interface Template {
  id: string;
  label: string;
  body: string;
}

export interface Intake {
  assign: string;
  callMinutes: number;
  source: string;
}

export interface VehicleType {
  id: string;
  label: string;
  next_km: number;
  next_months: number;
}

export interface Make {
  type: string;
  name: string;
  models: string[];
}

export interface Booking {
  on: boolean;
  days: number;
  notice: number;
  atOnce: number;
  closed: number[];
  note: string;
}

export interface DemoFlags {
  enabled: boolean;
  local: boolean;
}

export interface Auth {
  mode: AuthMode;
  signedIn: boolean;
  setup: boolean;
}

export interface Person {
  id: string;
  name: string;
  username: string;
  role: string;
  can: string[];
  maxDiscount: number;
}

export interface Carer {
  id: string;
  name: string;
  role: string;
}

export interface Balance {
  warehouse_id: string;
  name: string;
  qty: number;
}

export interface LedgerEntry {
  id: number;
  item_id: string;
  warehouse_id: string;
  document_id: string | null;
  delta: number;
  balance_after: number;
  unit_cost: number;
  occurred_at: string;
  reversal: boolean;
  number: string | null;
  type: DocumentType | null;
  reason: string | null;
  warehouse_name: string;
}

export interface LineInput {
  item_id: string;
  qty?: NumberInput;
  unit_cost?: NumberInput;
  actual_qty?: NumberInput;
}

export interface DocumentLine {
  id: number;
  document_id: string;
  item_id: string;
  qty: number;
  unit_cost: number;
  book_qty: number | null;
  actual_qty: number | null;
  code: string;
  name: string;
  unit: string;
  current_cost: number;
  stock: number;
  image?: string;
}

export interface Flow {
  day: string;
  in_value: number;
  out_value: number;
}

export interface TopItem {
  code: string;
  name: string;
  unit: string;
  qty: number;
}

export interface Role {
  id: string;
  label: string;
  can: string[];
  maxDiscount: number;
}

export interface AccessUser {
  id: string;
  username: string;
  name: string;
  role: string;
  active: boolean;
  created_at: string;
  last_login: string | null;
}

export interface RoleInput {
  id: string;
  label: string;
  can: string[];
  maxDiscount: NumberInput;
}

export interface AccessEntry {
  id: number;
  at: string;
  user_id: string;
  user_name: string;
  action: string;
  event: string;
  target: string;
  detail: string;
  approved_by: string;
}

export interface CareStep {
  days: number;
  kind: string;
  title: string;
}
