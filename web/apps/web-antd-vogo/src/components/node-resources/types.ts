/** 一个磁盘分区，大小是字节数。 */
export interface HostDisk {
  device: string;
  fsType: string;
  mountPoint: string;
  /** 程序目录在这个分区上，趋势图的磁盘使用率取它。 */
  own?: boolean;
  total: number | string;
  used: number | string;
  /** 和 df 一致的使用率（百分比），不等于已用除以总量：系统留了一部分给 root。 */
  usedPercent: number;
}

/** 趋势图上的一个点；这个时间段没有样本或没采到时 value 为空，图上断开。 */
export interface TrendPoint {
  at: string;
  value: null | number;
}
