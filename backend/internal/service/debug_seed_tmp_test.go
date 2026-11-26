package service
import "testing"
func TestDebugSeedTmp(t *testing.T) {
 cfg:=seedTestConfig(); cfg.FlinkStateRoot="s3://production-flink-state/tenant-a"
 s:=NewArtifactTemplateService(cfg)
 m:=s.buildGeneratedDefaultFlinkDeployment(seedTestJob())
 t.Log(m)
}
