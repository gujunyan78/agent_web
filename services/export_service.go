package services

import (
	"encoding/csv"
	"fmt"
	"io"
	"time"

	"agent_web/models"
)

// ExportService 导出服务：CSV 生成
type ExportService struct {
	DataService *DataService
}

// writeBOM 写入 UTF-8 BOM 头（0xEF, 0xBB, 0xBF）
func writeBOM(w io.Writer) error {
	_, err := w.Write([]byte{0xEF, 0xBB, 0xBF})
	return err
}

// ExportCustomers 导出客户列表为 CSV
// Headers: ID, 用户名, 显示名称, 域名, 渠道, 余额
func (s *ExportService) ExportCustomers(w io.Writer, scope models.DataScope, search string) error {
	if err := writeBOM(w); err != nil {
		return err
	}

	writer := csv.NewWriter(w)
	defer writer.Flush()

	if err := writer.Write([]string{"ID", "用户名", "显示名称", "域名", "渠道", "余额"}); err != nil {
		return err
	}

	customers, _, err := s.DataService.GetCustomers(scope, search, 1, 100000)
	if err != nil {
		return err
	}

	for _, c := range customers {
		row := []string{
			fmt.Sprintf("%d", c.ID),
			c.Username,
			c.DisplayName,
			c.Domain,
			c.Channel,
			fmt.Sprintf("%.2f", c.Balance),
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}

	return nil
}

// ExportTopUps 导出充值记录为 CSV
// Headers: ID, 用户ID, 金额, 完成时间
// Amount 直接使用，不进行额度换算
func (s *ExportService) ExportTopUps(w io.Writer, scope models.DataScope, customerID uint) error {
	if err := writeBOM(w); err != nil {
		return err
	}

	writer := csv.NewWriter(w)
	defer writer.Flush()

	if err := writer.Write([]string{"ID", "用户ID", "金额", "完成时间"}); err != nil {
		return err
	}

	topUps, _, err := s.DataService.GetCustomerTopUps(scope, customerID, 1, 100000)
	if err != nil {
		return err
	}

	for _, t := range topUps {
		completeTime := ""
		if t.CompleteTime != nil {
			completeTime = t.CompleteTime.Format("2006-01-02 15:04:05")
		}
		row := []string{
			fmt.Sprintf("%d", t.ID),
			fmt.Sprintf("%d", t.UserID),
			fmt.Sprintf("%.2f", t.Amount),
			completeTime,
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}

	return nil
}

// ExportQuotaData 导出消费记录为 CSV
// Headers: ID, 用户ID, 金额, 创建时间
// Amount 已由 DataService 完成换算
func (s *ExportService) ExportQuotaData(w io.Writer, scope models.DataScope, customerID uint) error {
	if err := writeBOM(w); err != nil {
		return err
	}

	writer := csv.NewWriter(w)
	defer writer.Flush()

	if err := writer.Write([]string{"ID", "用户ID", "金额", "创建时间"}); err != nil {
		return err
	}

	quotaData, _, err := s.DataService.GetCustomerQuotaData(scope, customerID, 1, 100000)
	if err != nil {
		return err
	}

	for _, q := range quotaData {
		row := []string{
			fmt.Sprintf("%d", q.ID),
			fmt.Sprintf("%d", q.UserID),
			fmt.Sprintf("%.2f", q.Amount),
			q.CreatedAt.Format("2006-01-02 15:04:05"),
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}

	return nil
}

// ExportLogs 导出使用明细为 CSV
// Headers: ID, 创建时间, 模型名称, Token名称, 提示Token数, 完成Token数, 额度消耗, 使用时长, 请求ID
// Quota 已由 DataService 完成换算
func (s *ExportService) ExportLogs(w io.Writer, scope models.DataScope, customerID uint) error {
	if err := writeBOM(w); err != nil {
		return err
	}

	writer := csv.NewWriter(w)
	defer writer.Flush()

	if err := writer.Write([]string{"ID", "创建时间", "模型名称", "Token名称", "提示Token数", "完成Token数", "额度消耗", "使用时长", "请求ID"}); err != nil {
		return err
	}

	logs, _, err := s.DataService.GetCustomerLogs(scope, customerID, 1, 100000)
	if err != nil {
		return err
	}

	for _, l := range logs {
		row := []string{
			fmt.Sprintf("%d", l.ID),
			l.CreatedAt.Format("2006-01-02 15:04:05"),
			l.ModelName,
			l.TokenName,
			fmt.Sprintf("%d", l.PromptTokens),
			fmt.Sprintf("%d", l.CompletionTokens),
			fmt.Sprintf("%.2f", l.Quota),
			fmt.Sprintf("%d", l.UseTime),
			l.RequestID,
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}

	return nil
}

// ExportSalesPerformance 导出销售业绩为 CSV
// Headers: 销售ID, 销售名称, 渠道ID, 客户数, 充值总额, 消费总额
func (s *ExportService) ExportSalesPerformance(w io.Writer, scope models.DataScope, startTime, endTime *time.Time) error {
	if err := writeBOM(w); err != nil {
		return err
	}

	writer := csv.NewWriter(w)
	defer writer.Flush()

	if err := writer.Write([]string{"销售ID", "销售名称", "渠道ID", "客户数", "充值总额", "消费总额"}); err != nil {
		return err
	}

	performances, err := s.DataService.GetSalesPerformance(scope, startTime, endTime)
	if err != nil {
		return err
	}

	for _, p := range performances {
		row := []string{
			fmt.Sprintf("%d", p.SalesID),
			p.SalesName,
			p.ChannelID,
			fmt.Sprintf("%d", p.CustomerCount),
			fmt.Sprintf("%.2f", p.TotalTopUp),
			fmt.Sprintf("%.2f", p.TotalConsume),
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}

	return nil
}
