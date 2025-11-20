package infra

import (
	"context"
	"testing"
	"time"
)

// TestNewBaseCluster 测试创建新的集群
func TestNewBaseCluster(t *testing.T) {
	nodes := []Node{
		NewMockNode("node1", 100),
		NewMockNode("node2", 200),
	}
	errCh := make(chan error, 10)

	c := NewBaseCluster("test-network", nodes, time.Second, 10, errCh)

	if c == nil {
		t.Fatal("expected cluster to be created")
	}

	if len(c.nodes) != 2 {
		t.Errorf("expected 2 nodes, got %d", len(c.nodes))
	}

	if c.monitorInterval != time.Second {
		t.Errorf("expected monitor interval to be 1s, got %v", c.monitorInterval)
	}

	if c.maxHeightLag != 10 {
		t.Errorf("expected max height lag to be 10, got %d", c.maxHeightLag)
	}
}

// TestCluster_ConcurrentAccess 测试集群在并发读写下的安全性
func TestCluster_ConcurrentAccess(t *testing.T) {
	nodes := []Node{
		NewMockNode("node1", 100),
		NewMockNode("node2", 200),
	}
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", nodes, 50*time.Millisecond, 10, errCh)

	c.Start()
	defer c.Stop()

	// 并发读取
	done := make(chan bool)
	for i := 0; i < 5; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				c.RandomBest()
				c.Nodes()
			}
			done <- true
		}()
	}

	// 并发写入
	go func() {
		for i := 0; i < 10; i++ {
			newNodes := []Node{
				NewMockNode("node1", uint64(100+i)),
				NewMockNode("node2", uint64(200+i)),
			}
			c.SetNodes(newNodes)
			time.Sleep(10 * time.Millisecond)
		}
	}()

	// 等待所有读取完成
	for i := 0; i < 5; i++ {
		<-done
	}
}

func TestCluster_RandomBest(t *testing.T) {
	tests := []struct {
		name      string
		nodes     []Node
		wantNames map[string]bool // 可能的节点名称集合
	}{
		{
			name: "single best node",
			nodes: []Node{
				NewMockNode("node1", 100),
				NewMockNode("node2", 200),
				NewMockNode("node3", 150),
			},
			wantNames: map[string]bool{"node2": true},
		},
		{
			name: "multiple best nodes with same height",
			nodes: []Node{
				NewMockNode("node1", 200),
				NewMockNode("node2", 200),
				NewMockNode("node3", 150),
			},
			wantNames: map[string]bool{"node1": true, "node2": true},
		},
		{
			name: "all nodes with same height",
			nodes: []Node{
				NewMockNode("node1", 100),
				NewMockNode("node2", 100),
				NewMockNode("node3", 100),
			},
			wantNames: map[string]bool{"node1": true, "node2": true, "node3": true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errCh := make(chan error, 10)
			c := NewBaseCluster("test-network", tt.nodes, time.Second, 10, errCh)
			c.recomputeBest()

			// 测试多次获取，确保返回的都是预期的节点
			for i := 0; i < 10; i++ {
				best := c.RandomBest()
				if best == nil {
					t.Fatal("expected best node, got nil")
				}

				if !tt.wantNames[best.Name()] {
					t.Errorf("unexpected node name: %s, want one of %v", best.Name(), tt.wantNames)
				}
			}
		})
	}
}

// TestCluster_RandomBest_EmptyCluster 测试空集群的随机最佳节点
func TestCluster_RandomBest_EmptyCluster(t *testing.T) {
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", []Node{}, time.Second, 10, errCh)

	best := c.RandomBest()
	if best != nil {
		t.Errorf("expected nil for empty cluster, got %v", best)
	}
}

// TestCluster_RandomBest_NoValidNodes 测试没有有效节点时的随机最佳节点
func TestCluster_RandomBest_NoValidNodes(t *testing.T) {
	nodes := []Node{
		NewMockNode("node1", 0), // height 0 表示无效节点
		NewMockNode("node2", 0),
	}
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", nodes, time.Second, 10, errCh)
	c.recomputeBest()

	best := c.RandomBest()
	if best != nil {
		t.Errorf("expected nil when no valid nodes, got %v", best)
	}
}

// TestCluster_Nodes 测试获取节点列表
func TestCluster_Nodes(t *testing.T) {
	nodes := []Node{
		NewMockNode("node1", 100),
		NewMockNode("node2", 200),
	}
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", nodes, time.Second, 10, errCh)

	got := c.Nodes()
	if len(got) != 2 {
		t.Errorf("expected 2 nodes, got %d", len(got))
	}

	// 验证返回的是副本，修改不影响原始数据
	got[0] = nil
	if c.nodes[0] == nil {
		t.Error("modifying returned slice should not affect internal nodes")
	}
}

// TestCluster_SetNodes 测试设置节点列表
func TestCluster_SetNodes(t *testing.T) {
	initialNodes := []Node{
		NewMockNode("node1", 100),
	}
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", initialNodes, time.Second, 10, errCh)

	newNodes := []Node{
		NewMockNode("node2", 200),
		NewMockNode("node3", 300),
	}
	c.SetNodes(newNodes)

	got := c.Nodes()
	if len(got) != 2 {
		t.Errorf("expected 2 nodes after SetNodes, got %d", len(got))
	}

	// 验证最佳节点也被重新计算
	best := c.RandomBest()
	if best == nil {
		t.Fatal("expected best node after SetNodes")
	}
	if best.Name() != "node3" {
		t.Errorf("expected best node to be node3, got %s", best.Name())
	}
}

// TestCluster_MonitorLoop_UpdatesBest 测试监控循环更新最佳节点
func TestCluster_MonitorLoop_UpdatesBest(t *testing.T) {
	node1 := NewMockNode("node1", 100)
	node2 := NewMockNode("node2", 100)

	nodes := []Node{node1, node2}
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", nodes, 50*time.Millisecond, 10, errCh)

	c.Start()
	defer c.Stop()

	// 初始最佳节点应该是 node1 或 node2
	initial := c.RandomBest()
	if initial == nil {
		t.Fatal("expected initial best node")
	}

	// 更新 node2 的高度
	node2.SetLatestHeight(200)

	// 等待监控循环更新
	time.Sleep(150 * time.Millisecond)

	// 现在最佳节点应该只有 node2
	for i := 0; i < 5; i++ {
		best := c.RandomBest()
		if best.Name() != "node2" {
			t.Errorf("expected best node to be node2, got %s", best.Name())
		}
	}
}

// TestCluster_RecomputeBest 测试重新计算最佳节点
func TestCluster_RecomputeBest(t *testing.T) {
	node1 := NewMockNode("node1", 100)
	node2 := NewMockNode("node2", 200)
	node3 := NewMockNode("node3", 150)

	nodes := []Node{node1, node2, node3}
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", nodes, time.Second, 10, errCh)

	// 初始计算
	c.recomputeBest()
	best := c.RandomBest()
	if best.Name() != "node2" {
		t.Errorf("expected best node to be node2, got %s", best.Name())
	}

	// 更新节点高度
	node3.SetLatestHeight(250)
	c.recomputeBest()

	best = c.RandomBest()
	if best.Name() != "node3" {
		t.Errorf("expected best node to be node3 after height update, got %s", best.Name())
	}
}

// TestCluster_StartStop 测试集群的启动和停止
func TestCluster_StartStop(t *testing.T) {
	nodes := []Node{
		NewMockNode("node1", 100),
	}
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", nodes, 100*time.Millisecond, 10, errCh)

	err := c.Start()
	if err != nil {
		t.Fatalf("failed to start cluster: %v", err)
	}

	// 等待一段时间让监控循环运行
	time.Sleep(250 * time.Millisecond)

	err = c.Stop()
	if err != nil {
		t.Fatalf("failed to stop cluster: %v", err)
	}

	// 验证上下文已被取消
	select {
	case <-c.ctx.Done():
		// 预期行为
	default:
		t.Error("expected context to be cancelled after Stop")
	}
}

// TestCluster_CheckHeightLag 测试高度延迟检查
func TestCluster_CheckHeightLag(t *testing.T) {
	node1 := NewMockNode("node1", 100)
	node2 := NewMockNode("node2", 105)

	nodes := []Node{node1, node2}
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", nodes, time.Second, 10, errCh)

	// 设置 currentBest
	c.currentBest = node1

	// 差距在允许范围内
	c.recomputeBest()

	// 不应该有错误
	select {
	case err := <-errCh:
		t.Errorf("unexpected error in channel for no lag case: %v", err)
	case <-time.After(100 * time.Millisecond):
		// 预期行为，没有错误
		t.Log("no lag detected as expected")
	}

	// 差距超过 maxLag
	node2.SetLatestHeight(120)

	// 重新计算，node2 高度为 120，node1 为 100，差距 20 > maxLag 10
	c.recomputeBest()

	// 应该有错误发送到 errCh
	select {
	case err := <-errCh:
		if err == nil {
			t.Error("expected error in channel for lag case")
		}
		t.Logf("received expected lag error: %v", err)
	case <-time.After(100 * time.Millisecond):
		t.Error("expected error to be sent to channel for lag case")
	}
}

func TestCluster_HandleError(t *testing.T) {
	nodes := []Node{
		NewMockNode("node1", 100),
	}
	errCh := make(chan error, 10)
	c := NewBaseCluster("test-network", nodes, time.Second, 10, errCh)

	ctx := context.Background()
	testErr := context.DeadlineExceeded
	metadata := map[string]interface{}{"key": "value"}

	c.HandleError(ctx, testErr, metadata)

	// Verify error is sent to errCh
	select {
	case err := <-errCh:
		if err != testErr {
			t.Errorf("expected error %v, got %v", testErr, err)
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("expected error to be sent to errCh")
	}
}
