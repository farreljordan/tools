package stacktrace

import (
	"sort"
	"strings"
)

// libraries are packages that are never the reader's own code, with the name
// shown for a folded group. Longer prefixes win.
var libraries = map[string]string{
	"java": "Java", "javax": "Java", "jakarta": "Jakarta", "jdk": "Java", "sun": "Java", "com.sun": "Java",
	"com.oracle": "Oracle", "oracle": "Oracle",
	"kotlin": "Kotlin", "kotlinx": "Kotlin", "_COROUTINE": "Kotlin", "scala": "Scala", "akka": "Akka",
	"groovy": "Groovy", "org.codehaus.groovy": "Groovy", "org.apache.groovy": "Groovy", "clojure": "Clojure",
	"org.springframework": "Spring", "org.springdoc": "Springdoc", "springfox": "Springfox", "io.spring": "Spring",
	"org.apache.catalina": "Tomcat", "org.apache.tomcat": "Tomcat", "org.apache.coyote": "Tomcat", "org.apache.jasper": "Tomcat",
	"org.apache.kafka": "Kafka", "io.confluent": "Confluent", "org.apache.http": "HttpClient", "org.apache.hc": "HttpClient",
	"org.apache.dubbo": "Dubbo", "org.apache.ibatis": "MyBatis", "org.mybatis": "MyBatis", "com.baomidou": "MyBatis",
	"org.apache": "Apache", "org.eclipse": "Eclipse", "org.eclipse.jetty": "Jetty",
	"com.mongodb": "MongoDB", "org.mongodb": "MongoDB", "org.bson": "MongoDB", "io.mongock": "Mongock", "com.github.cloudyrock": "Mongock",
	"io.netty": "Netty", "reactor": "Reactor", "io.projectreactor": "Reactor", "org.reactivestreams": "Reactor", "io.reactivex": "RxJava", "rx": "RxJava",
	"io.undertow": "Undertow", "org.xnio": "Undertow", "org.jboss": "JBoss", "org.wildfly": "JBoss",
	"org.hibernate": "Hibernate", "com.zaxxer": "Hikari", "org.postgresql": "PostgreSQL", "com.mysql": "MySQL", "org.mariadb": "MariaDB",
	"com.microsoft": "Microsoft", "com.azure": "Azure", "org.h2": "H2", "org.jooq": "jOOQ", "com.querydsl": "Querydsl",
	"org.flywaydb": "Flyway", "liquibase": "Liquibase", "com.alibaba": "Alibaba", "net.sf.jsqlparser": "JSqlParser",
	"com.fasterxml": "Jackson", "tools.jackson": "Jackson", "com.google": "Google", "com.jayway": "JsonPath", "net.minidev": "JsonPath", "org.json": "JSON", "org.yaml": "SnakeYAML",
	"io.lettuce": "Lettuce", "redis.clients": "Jedis", "org.redisson": "Redisson", "com.github.benmanes": "Caffeine", "com.hazelcast": "Hazelcast", "net.sf.ehcache": "Ehcache", "org.ehcache": "Ehcache",
	"feign": "Feign", "okhttp3": "OkHttp", "com.squareup": "OkHttp", "okio": "OkHttp", "retrofit2": "Retrofit", "com.netflix": "Netflix", "io.github.resilience4j": "Resilience4j", "io.github.openfeign": "Feign",
	"io.grpc": "gRPC", "com.rabbitmq": "RabbitMQ", "org.elasticsearch": "Elasticsearch", "co.elastic": "Elastic", "org.opensearch": "OpenSearch", "software.amazon": "AWS", "com.amazonaws": "AWS",
	"ch.qos.logback": "Logback", "org.slf4j": "SLF4J", "net.logstash": "Logstash", "io.micrometer": "Micrometer", "io.prometheus": "Prometheus", "io.opentelemetry": "OpenTelemetry", "io.opentracing": "OpenTracing", "io.jaegertracing": "Jaeger",
	"brave": "Brave", "zipkin2": "Zipkin", "datadog": "Datadog", "com.datadog": "Datadog", "com.newrelic": "New Relic", "io.sentry": "Sentry", "com.dynatrace": "Dynatrace",
	"net.bytebuddy": "proxies", "net.sf.cglib": "proxies", "javassist": "proxies", "org.objenesis": "proxies", "org.aspectj": "AspectJ", "aj.org": "AspectJ", "org.mapstruct": "MapStruct", "lombok": "Lombok",
	"io.jsonwebtoken": "JJWT", "com.nimbusds": "Nimbus", "com.auth0": "Auth0", "org.bouncycastle": "Bouncy Castle", "org.quartz": "Quartz", "net.javacrumbs": "ShedLock", "com.cronutils": "cron-utils", "org.thymeleaf": "Thymeleaf", "freemarker": "FreeMarker",
	"io.vertx": "Vert.x", "io.quarkus": "Quarkus", "io.smallrye": "SmallRye", "io.micronaut": "Micronaut", "io.dropwizard": "Dropwizard", "org.glassfish": "Jersey", "io.vavr": "Vavr", "org.modelmapper": "ModelMapper", "org.joda": "Joda-Time",
	"org.camunda": "Camunda", "io.camunda": "Camunda", "io.temporal": "Temporal", "io.debezium": "Debezium", "io.swagger": "Swagger", "io.fabric8": "Fabric8", "io.kubernetes": "Kubernetes", "com.slack": "Slack",
	"org.junit": "JUnit", "junit": "JUnit", "org.testng": "TestNG", "org.mockito": "Mockito", "org.assertj": "AssertJ", "org.hamcrest": "Hamcrest", "org.testcontainers": "Testcontainers", "com.github.dockerjava": "Testcontainers", "io.restassured": "REST Assured", "org.awaitility": "Awaitility",
	"org.gradle": "Gradle", "worker.org.gradle": "Gradle", "com.intellij": "IntelliJ", "org.jetbrains": "JetBrains", "org.codehaus": "Codehaus",
}

func matches(pkg, prefix string) bool {
	return strings.HasPrefix(pkg, prefix) && (len(pkg) == len(prefix) || pkg[len(prefix)] == '.')
}

// library returns the display name of the library a package belongs to.
func library(pkg string) string {
	for p := pkg; p != ""; {
		if n, ok := libraries[p]; ok {
			return n
		}
		i := strings.LastIndexByte(p, '.')
		if i < 0 {
			break
		}
		p = p[:i]
	}
	return abbreviated(pkg)
}

// abbreviated recognises packages a logger shortened to initials, such as
// o.s.web.servlet or c.mongodb.internal. "c.b" can be anyone's, so com needs
// the next word in full.
func abbreviated(pkg string) string {
	s := strings.Split(pkg, ".")
	if len(s[0]) != 1 {
		return ""
	}
	for _, a := range [...][2]string{
		{"o.s", "Spring"}, {"o.a.c", "Tomcat"}, {"o.a.t", "Tomcat"}, {"o.a.k", "Kafka"}, {"o.a", "Apache"}, {"o.h", "Hibernate"}, {"o.e.j", "Jetty"},
		{"i.n", "Netty"}, {"r.c", "Reactor"}, {"s.r", "Java"}, {"j", "Java"},
	} {
		if matches(pkg, a[0]) {
			return a[1]
		}
	}
	name, best := "", 0
	for lib, n := range libraries {
		l := strings.Split(lib, ".")
		if len(l) < 2 || len(l) > len(s) || len(l) < best || len(l) == best && n > name {
			continue
		}
		ok := l[0][0] == s[0][0] && l[1] == s[1]
		for i := 2; ok && i < len(l); i++ {
			ok = l[i] == s[i] || len(s[i]) == 1 && l[i][0] == s[i][0]
		}
		if ok {
			name, best = n, len(l)
		}
	}
	return name
}

// generated reports proxies and lambda classes: they carry the name of the
// reader's class, but nobody wrote a line of them.
func generated(f Frame) bool {
	return strings.Contains(f.Class, "$$") || strings.Contains(f.Class, "$Proxy") || f.where == "<generated>"
}

// owner decides which lines are the reader's own code.
type owner struct {
	prefixes []string        // set by the reader, or found in jar names
	exact    bool            // only prefixes count
	bases    map[string]bool // com.acme, seen in full in the text
}

// newOwner uses the packages the reader named. Without any, everything that
// is not a known library is theirs; if the logger printed where each class
// came from, that is used too.
func newOwner(packages string, traces []*Trace) owner {
	var o owner
	for _, p := range strings.FieldsFunc(packages, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		if p = strings.Trim(p, ".*"); p != "" {
			o.prefixes, o.exact = append(o.prefixes, p), true
		}
	}
	if o.exact {
		return o
	}
	seen := map[string]bool{}
	o.bases = map[string]bool{}
	for _, t := range traces {
		t.each(func(e *Exception) {
			for _, f := range e.Frames {
				if p := f.pkg(); p != "" && (len(p) < 2 || p[1] != '.') && !generated(f) && library(p) == "" {
					o.bases[base(p)] = true
				}
				if strings.HasPrefix(f.jar, "classes") && library(f.pkg()) == "" {
					if r := base(f.pkg()); !seen[r] {
						seen[r] = true
						o.prefixes = append(o.prefixes, r)
					}
				}
			}
		})
	}
	o.exact = len(o.prefixes) > 0
	return o
}

// base is the part of a package that names its owner: com.acme.
func base(pkg string) string {
	s := strings.SplitN(pkg, ".", 3)
	if len(s) > 2 {
		s = s[:2]
	}
	return strings.Join(s, ".")
}

func (o owner) own(f Frame) bool {
	if generated(f) {
		return false
	}
	p := f.pkg()
	short := len(p) > 1 && p[1] == '.'
	if o.exact {
		for _, x := range o.prefixes {
			if matches(p, x) || matches(f.Class, x) || short && initials(p, x) {
				return true
			}
		}
		return false
	}
	if library(p) != "" {
		return false
	}
	if !short {
		return true
	}
	// c.a.b.Service: whose it is shows only next to names in full.
	for x := range o.bases {
		if initials(p, x) {
			return true
		}
	}
	if len(o.bases) > 0 {
		return false
	}
	for lib := range libraries {
		if strings.Contains(lib, ".") && initials(p, lib) {
			return false
		}
	}
	return true
}

// initials reports whether pkg can be a shortened package below prefix.
func initials(pkg, prefix string) bool {
	a, b := strings.Split(pkg, "."), strings.Split(prefix, ".")
	if len(a) < len(b) {
		return false
	}
	for i, w := range b {
		if a[i] != w && (len(a[i]) != 1 || w == "" || a[i][0] != w[0]) {
			return false
		}
	}
	return true
}

// found describes the packages taken as the reader's, for the hint of the
// field that changes them.
func (o owner) found(traces []*Trace) string {
	n := map[string]int{}
	for _, t := range traces {
		t.each(func(e *Exception) {
			for _, f := range e.Frames {
				if f.pkg() != "" && o.own(f) {
					n[base(f.pkg())]++
				}
			}
		})
	}
	return strings.Join(top(n, 3), ", ")
}

// names says which libraries a folded run of lines is from, most lines first.
func names(fs []Frame) string {
	n := map[string]int{}
	for _, f := range fs {
		l := library(f.pkg())
		if generated(f) {
			l = "proxies"
		} else if l == "" {
			l = base(f.pkg())
		}
		if l != "" {
			n[l]++
		}
	}
	s := strings.Join(top(n, 3), ", ")
	if len(n) > 3 {
		s += "…"
	}
	return s
}

func top(n map[string]int, max int) []string {
	var ks []string
	for k := range n {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		if n[ks[i]] != n[ks[j]] {
			return n[ks[i]] > n[ks[j]]
		}
		return ks[i] < ks[j]
	})
	return ks[:min(len(ks), max)]
}
