package logforward

import (
	"context"
	"crypto/tls"
	"net"
	"strings"

	"github.com/IBM/sarama"
	"github.com/xdg-go/scram"
)

// kafkaSender 用 sarama 的同步生产者写 Kafka：每条日志一个消息，消息键是租户编号（同一租户的日志落在同一分区、保持顺序），
// 要求所有同步副本确认收到；开启幂等发送，生产者重试不会在 Kafka 里写出重复消息。
type kafkaSender struct {
	topic    string
	producer sarama.SyncProducer
}

// newKafkaProducer 可在测试里替换成内存里的生产者。
var newKafkaProducer = func(brokers []string, config *sarama.Config) (sarama.SyncProducer, error) {
	return sarama.NewSyncProducer(brokers, config)
}

func newKafkaSender(c Config, dial dialFunc) (Sender, error) {
	brokers := make([]string, 0, len(c.Settings.Brokers))
	for _, broker := range c.Settings.Brokers {
		brokers = append(brokers, strings.TrimSpace(broker))
	}
	producer, err := newKafkaProducer(brokers, kafkaConfig(c, dial))
	if err != nil {
		return nil, err
	}
	return &kafkaSender{topic: c.Settings.Topic, producer: producer}, nil
}

// kafkaConfig 按设置组装生产者配置；建连用 transport 给出的函数，租户目标连不到内网。
func kafkaConfig(c Config, dial dialFunc) *sarama.Config {
	config := sarama.NewConfig()
	config.ClientID = "vogo-log-forward"
	config.Version = sarama.V2_8_0_0
	config.Producer.RequiredAcks = sarama.WaitForAll
	config.Producer.Idempotent = true
	config.Producer.Return.Successes = true
	config.Producer.Retry.Max = 3
	config.Producer.Timeout = RequestTimeout
	config.Producer.Partitioner = sarama.NewHashPartitioner
	config.Net.MaxOpenRequests = 1
	config.Net.DialTimeout = RequestTimeout
	config.Net.ReadTimeout = RequestTimeout
	config.Net.WriteTimeout = RequestTimeout
	config.Metadata.Retry.Max = 1
	config.Net.Proxy.Enable = true
	config.Net.Proxy.Dialer = contextDialer{dial: dial}
	if c.Settings.TLS {
		config.Net.TLS.Enable = true
		config.Net.TLS.Config = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	if c.Settings.SASLMechanism != "" {
		config.Net.SASL.Enable = true
		config.Net.SASL.User = c.Settings.Username
		config.Net.SASL.Password = c.Secret
		switch c.Settings.SASLMechanism {
		case "SCRAM-SHA-256":
			config.Net.SASL.Mechanism = sarama.SASLTypeSCRAMSHA256
			config.Net.SASL.SCRAMClientGeneratorFunc = func() sarama.SCRAMClient { return &scramClient{hash: scram.SHA256} }
		case "SCRAM-SHA-512":
			config.Net.SASL.Mechanism = sarama.SASLTypeSCRAMSHA512
			config.Net.SASL.SCRAMClientGeneratorFunc = func() sarama.SCRAMClient { return &scramClient{hash: scram.SHA512} }
		default:
			config.Net.SASL.Mechanism = sarama.SASLTypePlaintext
		}
	}
	return config
}

func (s *kafkaSender) Send(_ context.Context, events []Event) error {
	messages := make([]*sarama.ProducerMessage, 0, len(events))
	for _, event := range events {
		value, err := event.JSON()
		if err != nil {
			return err
		}
		messages = append(messages, &sarama.ProducerMessage{
			Topic: s.topic,
			Key:   sarama.StringEncoder(event.TenantID),
			Value: sarama.ByteEncoder(value),
			Headers: []sarama.RecordHeader{
				{Key: []byte("id"), Value: []byte(event.ID)},
				{Key: []byte("type"), Value: []byte(event.Type)},
			},
		})
	}
	return s.producer.SendMessages(messages)
}

func (s *kafkaSender) Close() error { return s.producer.Close() }

// contextDialer 让 sarama 用指定的建连函数（租户目标走出站安全策略）。
type contextDialer struct {
	dial dialFunc
}

func (d contextDialer) Dial(network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), RequestTimeout)
	defer cancel()
	return d.dial(ctx, network, address)
}

// scramClient 是 sarama 要求调用方提供的 SCRAM 实现。
type scramClient struct {
	hash         scram.HashGeneratorFcn
	conversation *scram.ClientConversation
}

func (c *scramClient) Begin(userName, password, authzID string) error {
	client, err := c.hash.NewClient(userName, password, authzID)
	if err != nil {
		return err
	}
	c.conversation = client.NewConversation()
	return nil
}

func (c *scramClient) Step(challenge string) (string, error) { return c.conversation.Step(challenge) }

func (c *scramClient) Done() bool { return c.conversation.Done() }
