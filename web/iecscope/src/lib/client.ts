import { invoke } from './api'
import type { Settings } from './api'
import type {
  ListStationsReq,
  ListStationsRes,
  ListLinksReq,
  ListLinksRes,
  GetStationDetailReq,
  GetStationDetailRes,
  GetLinkDetailReq,
  GetLinkDetailRes,
  ListPointsReq,
  ListPointsRes,
  ListPointsByCursorReq,
  ListPointsByCursorRes,
  QueryLatestReq,
  QueryLatestRes,
  QuerySeriesReq,
  QuerySeriesRes,
  QueryRecordsReq,
  QueryRecordsRes,
  QueryChangesReq,
  QueryChangesRes,
  QueryTypeStatsReq,
  QueryTypeStatsRes,
  QueryPointStatsReq,
  QueryPointStatsRes,
  QueryConsumptionReq,
  QueryConsumptionRes,
  QueryPointConsumptionReq,
  QueryAnalogStatsReq,
  QueryAnalogStatsRes,
  QueryPointAnalogStatsReq,
  QueryCountStatsReq,
  QueryCountStatsRes,
  QueryRawReq,
  RawResult,
  GetDataDictionaryReq,
  GetDataDictionaryRes,
  ListBusinessTypesReq,
  ListBusinessTypesRes,
  ListDevicesReq,
  ListDevicesRes,
  ListDevicesByCursorReq,
  ListDevicesByCursorRes,
  ListTablesReq,
  ListTablesRes,
  DescribeTableReq,
  TableDetail,
  DeletePointSubtableReq,
  DeletePointSubtableRes,
  ClearPointSubtableReq,
  ClearPointSubtableRes,
  ClearStableDataReq,
  ClearStableDataRes,
  SyncPointMappingTagsReq,
  SyncPointMappingTagsRes,
} from '../types'

/**
 * IecScope API 客户端
 * 封装所有 15 个 RPC 方法 + 3 个辅助接口
 */
export class IecScopeClient {
  constructor(private settings: Settings) {}

  // ========================================
  // 目录查询
  // ========================================

  /**
   * 站点目录：点位/链路规模、活跃点位、数据量与首末上报时间
   */
  async listStations(req: ListStationsReq = {}): Promise<ListStationsRes> {
    return invoke<ListStationsRes>(this.settings, 'iecscope.listStations', req)
  }

  /**
   * 链路目录：按站点列出链路及其点位规模、活跃点位与首末上报时间
   */
  async listLinks(req: ListLinksReq = {}): Promise<ListLinksRes> {
    return invoke<ListLinksRes>(this.settings, 'iecscope.listLinks', req)
  }

  /**
   * 站点详情：点位/设备/业务类型绑定计数
   */
  async getStationDetail(req: GetStationDetailReq): Promise<GetStationDetailRes> {
    return invoke<GetStationDetailRes>(this.settings, 'iecscope.getStationDetail', req)
  }

  /**
   * 链路详情：点位/设备/业务类型绑定计数
   */
  async getLinkDetail(req: GetLinkDetailReq): Promise<GetLinkDetailRes> {
    return invoke<GetLinkDetailRes>(this.settings, 'iecscope.getLinkDetail', req)
  }

  /**
   * 时序点位目录：按站点/链路/类型列出点位元数据
   */
  async listPoints(req: ListPointsReq): Promise<ListPointsRes> {
    return invoke<ListPointsRes>(this.settings, 'iecscope.listPoints', req)
  }

  /**
   * 时序点位目录（游标分页）：下拉滚动加载，按 nextPageToken 继续翻页
   */
  async listPointsByCursor(req: ListPointsByCursorReq): Promise<ListPointsByCursorRes> {
    return invoke<ListPointsByCursorRes>(this.settings, 'iecscope.listPointsByCursor', req)
  }

  // ========================================
  // 数据查询
  // ========================================

  /**
   * 实时快照：按点位集合或站点/链路范围取最新记录
   */
  async queryLatest(req: QueryLatestReq): Promise<QueryLatestRes> {
    return invoke<QueryLatestRes>(this.settings, 'iecscope.queryLatest', req)
  }

  /**
   * 单点位曲线：原始点或窗口降采样
   */
  async querySeries(req: QuerySeriesReq): Promise<QuerySeriesRes> {
    return invoke<QuerySeriesRes>(this.settings, 'iecscope.querySeries', req)
  }

  /**
   * 单点位原始记录：排查、审计、回放
   */
  async queryRecords(req: QueryRecordsReq): Promise<QueryRecordsRes> {
    return invoke<QueryRecordsRes>(this.settings, 'iecscope.queryRecords', req)
  }

  /**
   * 变位查询：按离散状态点位类型查询时间窗内主值发生变化的记录
   */
  async queryChanges(req: QueryChangesReq): Promise<QueryChangesRes> {
    return invoke<QueryChangesRes>(this.settings, 'iecscope.queryChanges', req)
  }

  // ========================================
  // 统计分析
  // ========================================

  /**
   * 类型统计：每种点位类型的点位数、活跃点位数、数据量与首末时间
   */
  async queryTypeStats(req: QueryTypeStatsReq = {}): Promise<QueryTypeStatsRes> {
    return invoke<QueryTypeStatsRes>(this.settings, 'iecscope.queryTypeStats', req)
  }

  /**
   * 点位统计：每个点位的数据量、首末时间、最新值与断流查询
   */
  async queryPointStats(req: QueryPointStatsReq): Promise<QueryPointStatsRes> {
    return invoke<QueryPointStatsRes>(this.settings, 'iecscope.queryPointStats', req)
  }

  /**
   * 累计量统计（聚合级）：按站点/链路/业务设备聚合窗口内累计量差值
   */
  async queryConsumption(req: QueryConsumptionReq): Promise<QueryConsumptionRes> {
    return invoke<QueryConsumptionRes>(this.settings, 'iecscope.queryConsumption', req)
  }

  /**
   * 点位级累计量统计：按指定点位集合统计窗口内累计量差值
   */
  async queryPointConsumption(req: QueryPointConsumptionReq): Promise<QueryConsumptionRes> {
    return invoke<QueryConsumptionRes>(this.settings, 'iecscope.queryPointConsumption', req)
  }

  /**
   * 模拟量统计（聚合级）：按站点/链路/业务设备聚合窗口内模拟量均值/极值/条数
   */
  async queryAnalogStats(req: QueryAnalogStatsReq): Promise<QueryAnalogStatsRes> {
    return invoke<QueryAnalogStatsRes>(this.settings, 'iecscope.queryAnalogStats', req)
  }

  /**
   * 点位级模拟量统计：按指定点位集合统计窗口内均值/极值/条数
   */
  async queryPointAnalogStats(req: QueryPointAnalogStatsReq): Promise<QueryAnalogStatsRes> {
    return invoke<QueryAnalogStatsRes>(this.settings, 'iecscope.queryPointAnalogStats', req)
  }

  /**
   * 计数统计：按时间粒度统计窗口内记录条数（告警、事件、报文等）
   */
  async queryCountStats(req: QueryCountStatsReq): Promise<QueryCountStatsRes> {
    return invoke<QueryCountStatsRes>(this.settings, 'iecscope.queryCountStats', req)
  }

  // ========================================
  // 自定义查询
  // ========================================

  /**
   * 自定义只读 SQL：仅限内部运维/业务自助查询
   */
  async queryRaw(req: QueryRawReq): Promise<RawResult> {
    return invoke<RawResult>(this.settings, 'iecscope.queryRaw', req)
  }

  // ========================================
  // 字典与元数据
  // ========================================

  /**
   * 业务数据字典：点位类型、ASDU 类型、品质、状态、命令等固定枚举
   */
  async getDataDictionary(req: GetDataDictionaryReq = {}): Promise<GetDataDictionaryRes> {
    return invoke<GetDataDictionaryRes>(this.settings, 'iecscope.getDataDictionary', req)
  }

  /**
   * 业务类型字典：供前端下拉
   */
  async listBusinessTypes(req: ListBusinessTypesReq = {}): Promise<ListBusinessTypesRes> {
    return invoke<ListBusinessTypesRes>(this.settings, 'iecscope.listBusinessTypes', req)
  }

  /**
   * 设备下拉：按点位映射聚合 device_id / device_name / 点位数
   */
  async listDevices(req: ListDevicesReq = {}): Promise<ListDevicesRes> {
    return invoke<ListDevicesRes>(this.settings, 'iecscope.listDevices', req)
  }

  /**
   * 设备下拉（游标分页）：下拉滚动加载，按 nextPageToken 继续翻页
   */
  async listDevicesByCursor(req: ListDevicesByCursorReq = {}): Promise<ListDevicesByCursorRes> {
    return invoke<ListDevicesByCursorRes>(this.settings, 'iecscope.listDevicesByCursor', req)
  }

  /**
   * 超表目录：超表名、业务注释与列数
   */
  async listTables(req: ListTablesReq = {}): Promise<ListTablesRes> {
    return invoke<ListTablesRes>(this.settings, 'iecscope.listTables', req)
  }

  /**
   * 超表详情：列/标签定义、业务注释与 CREATE STABLE 语句
   */
  async describeTable(req: DescribeTableReq): Promise<TableDetail> {
    return invoke<TableDetail>(this.settings, 'iecscope.describeTable', req)
  }

  // ========================================
  // 高危运维操作
  // ========================================

  /**
   * 删除单个点位子表：stable 必须是内置超表目录中的超表。
   * 子表不存在时按幂等成功返回 existed=false。
   */
  async deletePointSubtable(req: DeletePointSubtableReq): Promise<DeletePointSubtableRes> {
    return invoke<DeletePointSubtableRes>(this.settings, 'iecscope.deletePointSubtable', req)
  }

  /**
   * 清空点位子表数据：单条 DELETE 清空该点位子表数据，保留子表结构与标签。
   */
  async clearPointSubtable(req: ClearPointSubtableReq): Promise<ClearPointSubtableRes> {
    return invoke<ClearPointSubtableRes>(this.settings, 'iecscope.clearPointSubtable', req)
  }

  /**
   * 清空超表数据：单条 DELETE 清空全部子表数据，保留超表、子表结构与标签。
   */
  async clearStableData(req: ClearStableDataReq): Promise<ClearStableDataRes> {
    return invoke<ClearStableDataRes>(this.settings, 'iecscope.clearStableData', req)
  }

  /**
   * 同步点位映射标签：按关系库当前映射刷新已落库 TDengine 子表的设备和业务类型标签。
   */
  async syncPointMappingTags(req: SyncPointMappingTagsReq): Promise<SyncPointMappingTagsRes> {
    return invoke<SyncPointMappingTagsRes>(this.settings, 'iecscope.syncPointMappingTags', req)
  }
}

/**
 * 创建 API 客户端实例
 */
export function createClient(settings: Settings): IecScopeClient {
  return new IecScopeClient(settings)
}
