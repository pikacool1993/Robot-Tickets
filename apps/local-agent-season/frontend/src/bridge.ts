export interface State { configured: boolean; serverURL: string; instanceID: string; loggedIn: boolean; agentName: string; clientNumber: string; expiresAt: string; connection: string; notice: string; authProtocol: 'wechat' | 'yyb' | '' }
export interface Form { username: string; password: string; client_number: string; remember: boolean; auth_protocol: 'wechat' | 'yyb' | ''; proxy?: string; confirmRestart?: boolean; resetTaskIDs?: boolean }
export interface TaskLog { id: number; count: number; at: string; text: string; level?: string }
export interface AddressForm { province: string; city: string; district: string; address: string; name: string; phone: string; region: string[] }
export interface ShippingAddress { form: AddressForm }
export interface Person { id: string; name: string; card: string; phone: string; self: boolean }
export interface ProtocolStatus { version?: string; kind: string; state: string; address: string; proxy: string; retries: number; message: string; affected: number[] }
export interface AuthAttempt { id: string; taskID: number; protocol: string; image: string; status: string; message: string; expiresAt: string }
export interface IPEntry { id:string; ip:string;port:number;user:string;expires:string;enabled:boolean;status:string;bound:number;testedAt:string;testMS:number;testResult:string }
export interface IPPool { direct:boolean;includeDirect:boolean;threshold:number;cooldownSec:number;entries:IPEntry[] }
export interface IPPoolView {pools:Record<string,IPPool>;bindings:Record<number,Record<string,{exit:string;failures:number}>>}
export interface SeasonTier { id: number; name: string; price: string; member_num: number }
export interface Task { id: number; tierNames?: string[]; viewerNames?: string[]; people?: Person[]; businessStatus: string; businessMessage: string; accountRestriction?: 'clear' | 'blocked' | 'unknown'; note: string; shippingAddress?: ShippingAddress; logs?: TaskLog[]; latest?: TaskLog; wechatNickname?: string; protocolAvatar?: string; protocolStatus?: string; paused?: boolean; authProtocol?: string }
export interface AutoRefreshSettings { enabled: boolean; intervalMinutes: number }
export interface SeasonOrderDelay { orderMinMS: number; orderMaxMS: number }
export interface FeishuStatus { enabled:boolean; configured:boolean; maskedWebhook:string; orderCreated:boolean; authExpired:boolean; syncedAt:string; syncError:string; lastResult:string; lastError:string; lastAt:string; pending:number; retryAt:string }
export interface OrderAlarmStatus { enabled: boolean; active: boolean; preview: boolean; count: number; error: string }
export interface TaskView { autoRefresh: AutoRefreshSettings; orderDelay: SeasonOrderDelay; catalog: { season: number; tiers: SeasonTier[] }; configError: string; tasks: Task[]; sale: { name: string; sale_at: string; enabled: boolean; now: string; status: string }; runs: Record<number, { status: string; message?: string; orderId?: string; tier?: { id: number; name: string; inventory: number } }> }
export interface StartResult { started: number[]; skipped: Record<string, string> }
export interface TaskCSVRow {
 index: number; line: number; registration: string; names: [string, string]; tiers: string; address: string; recipient: string; note: string;
 status: 'ready' | 'linked' | 'duplicate' | 'review' | 'error'; message: string; warning: string; taskId: number; defaultSelected: boolean
}
export interface TaskCSVPreview { rows: TaskCSVRow[]; created: number }
export interface SeasonOrder { id: string; taskId: number; saleName: string; tierName: string; viewerNames: string[]; createdAt: string }
interface Backend {
 UpdateWindowSizeTitle():Promise<void>;  GetProxyProfiles():Promise<ProxyProfile[]>; SaveProxyProfile(v:ProxyInput):Promise<void>; DeleteProxyProfile(id:number):Promise<void>; TestProxyProfile(id:number,province:string,city:string):Promise<ProxyTest>; GetProxyAccounts():Promise<ProxyAccount[]>; GetAccountProxy(ref:string):Promise<ProxySetting>; SaveAccountProxy(v:ProxySetting):Promise<void>; OpenYYBBackend():Promise<void>; BeginAuthorizationWithProxy(id:number,v:ScanProxy):Promise<AuthAttempt>;
 GetSeasonOrders(): Promise<SeasonOrder[]>
 GetTaskPersonDetails(id: number, personID: string): Promise<Person>
 SaveAutoRefreshSettings(settings: AutoRefreshSettings): Promise<void>; SaveSeasonOrderDelay(settings: SeasonOrderDelay): Promise<void>; GetFeishuStatus(): Promise<FeishuStatus>; TestFeishu(): Promise<void>
 GetOrderAlarm(): Promise<OrderAlarmStatus>; SaveOrderAlarm(enabled: boolean): Promise<void>; StopOrderAlarm(): Promise<void>; PreviewOrderAlarm(): Promise<void>
 RandomizeTaskIP(id: number): Promise<string>

 GetState(): Promise<State>; GetRememberedForm(): Promise<Form>; Login(form: Form): Promise<void>; Logout(): Promise<void>; ImportConfig(): Promise<void>
 GetTasks(): Promise<TaskView>; CreateTask(): Promise<Task>; DeleteTask(id: number): Promise<void>
 OpenTaskCSV(): Promise<TaskCSVPreview>; GetTaskCSVPreview(): Promise<TaskCSVPreview>; CommitTaskCSV(indices: number[], confirmedRows: number[]): Promise<TaskCSVPreview>; ExportTaskCSV(): Promise<boolean>
 SaveSeasonSelection(id: number, tiers: string[], names: string[]): Promise<void>; SaveTaskAddress(id: number, address: ShippingAddress | null): Promise<void>; SaveTaskNote(id: number, note: string): Promise<void>; CopyTaskLogs(id: number): Promise<void>; GetClientLogs(): Promise<TaskLog[]>; GetTaskDebugLogs(id: number): Promise<TaskLog[]>; CopyRuntimeLogs(id: number): Promise<void>
 StartSeasonTasks(id: number): Promise<StartResult>; StopSeasonTasks(id: number): Promise<void>; RefreshSeasonSale(): Promise<void>
 PrepareSeasonRepurchase(id: number): Promise<void>
 GetProtocolProxy(kind: string): Promise<string>; GetProtocolStatus(): Promise<ProtocolStatus>; ControlProtocol(action: string, confirmed: boolean): Promise<void>; BeginAuthorization(id: number): Promise<AuthAttempt>; GetAuthorization(id: number): Promise<AuthAttempt>; RefreshReferencePeople(id: number): Promise<void>
 GetIPPools(): Promise<IPPoolView>; SaveIPPool(k: string, direct: boolean, include: boolean, threshold: number, cooldown: number): Promise<void>; ImportIPPool(k: string, raw: string): Promise<string[]>; UpdateIPPoolEntry(k: string, id: string, action: string, line: string): Promise<void>; TestIPProxy(k: string, id: string): Promise<void>
}
declare global { interface Window { go?: { main: { App: Backend } } } }
export function backend(): Backend {
 if (!window.go?.main?.App) throw new Error('请通过看个球套票客户端打开此界面')
 return window.go.main.App
}

export interface ProxyProfile { id:number; name:string; provider:string; proxy_type:string; trade_no:string; authorization_mode:string; address:string; username:string; has_secret:boolean; bound:number }
export interface ProxyInput { id:number; name:string; provider:string; proxy_type:string; trade_no:string; api_key:string; authorization_mode:string; address:string; username:string; password:string }
export interface ProxyAccount { id:number; openid:string; nickname:string|null; status:string|null }
export interface ProxySetting { ref:string; mode:string; provider_profile_id:number|null; region_province:string; region_city:string; region_code:string; protocol_proxy_mode:string; refresh_ahead_minutes:number; keepalive_supported?:boolean; keepalive_note?:string }
export interface ScanProxy { provider_profile_id:number|null; mode?:string; region_province:string; region_city:string; scan_only:boolean }
export interface ProxyTest { resolved:boolean; proxy:string; exit_ip:string; exit_country:string; exit_region:string; exit_city:string; probe_error:string }
