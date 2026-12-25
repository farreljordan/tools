package shell

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/theme"
)

// traceLog is one error in a Spring Boot log, traceLogMore what came after it.
const traceLog = `2026-12-24T15:05:01.212+07:00  INFO 1 --- [booking] [           main] c.a.booking.BookingApplication           : Started BookingApplication in 4.1 seconds
2026-12-24T15:05:06.123+07:00 ERROR 1 --- [booking] [nio-8080-exec-7] c.a.booking.api.BookingController        : Could not confirm booking 881

com.acme.booking.BookingException: Booking 881 could not be confirmed
	at com.acme.booking.BookingService.confirm(BookingService.java:142)
	at com.acme.booking.BookingService$$SpringCGLIB$$0.confirm(<generated>)
	at com.acme.booking.api.BookingController.confirm(BookingController.java:57)
	at java.base/jdk.internal.reflect.DirectMethodHandleAccessor.invoke(DirectMethodHandleAccessor.java:103)
	at java.base/java.lang.reflect.Method.invoke(Method.java:580)
	at org.springframework.web.method.support.InvocableHandlerMethod.doInvoke(InvocableHandlerMethod.java:255)
	at org.springframework.web.servlet.DispatcherServlet.doDispatch(DispatcherServlet.java:1089)
	at org.springframework.web.servlet.FrameworkServlet.service(FrameworkServlet.java:885)
	at jakarta.servlet.http.HttpServlet.service(HttpServlet.java:658)
	at org.apache.catalina.core.ApplicationFilterChain.doFilter(ApplicationFilterChain.java:140)
	at org.apache.tomcat.util.threads.ThreadPoolExecutor.runWorker(ThreadPoolExecutor.java:1191)
	at java.base/java.lang.Thread.run(Thread.java:1583)
Caused by: org.springframework.dao.DataAccessResourceFailureException: Timed out while waiting for a server that matches WritableServerSelector; nested exception is com.mongodb.MongoTimeoutException: Timed out while waiting for a server that matches WritableServerSelector
	at org.springframework.data.mongodb.core.MongoExceptionTranslator.translate(MongoExceptionTranslator.java:91)
	at org.springframework.data.mongodb.core.MongoTemplate.execute(MongoTemplate.java:601)
	at com.acme.booking.store.SeatRepository.hold(SeatRepository.java:38)
	at com.acme.booking.BookingService.confirm(BookingService.java:139)
	... 11 more
Caused by: com.mongodb.MongoTimeoutException: Timed out while waiting for a server that matches WritableServerSelector
	at com.mongodb.internal.connection.BaseCluster.createTimeoutException(BaseCluster.java:392)
	at com.mongodb.internal.connection.BaseCluster.selectServer(BaseCluster.java:148)
	at com.mongodb.client.internal.MongoCollectionImpl.insertOne(MongoCollectionImpl.java:463)
	at org.springframework.data.mongodb.core.MongoTemplate.lambda$insertDocument$13(MongoTemplate.java:1525)
	at org.springframework.data.mongodb.core.MongoTemplate.execute(MongoTemplate.java:599)
	... 13 more
`

const traceLogMore = `2026-12-24T15:05:09.480+07:00 ERROR 1 --- [booking] [ntainer#0-0-C-1] o.s.k.l.KafkaMessageListenerContainer    : Error handler threw an exception

java.lang.NullPointerException: Cannot invoke "com.acme.booking.Seat.id()" because "seat" is null
	at com.acme.booking.events.SeatReleasedListener.lambda$onMessage$0(SeatReleasedListener.java:41)
	at java.base/java.util.ArrayList.forEach(ArrayList.java:1596)
	at com.acme.booking.events.SeatReleasedListener.onMessage(SeatReleasedListener.java:40)
	at org.springframework.kafka.listener.KafkaMessageListenerContainer$ListenerConsumer.run(KafkaMessageListenerContainer.java:1296)
	at java.base/java.lang.Thread.run(Thread.java:1583)
2026-12-24T15:05:12.480+07:00 ERROR 1 --- [booking] [ntainer#0-0-C-1] o.s.k.l.KafkaMessageListenerContainer    : Error handler threw an exception

java.lang.NullPointerException: Cannot invoke "com.acme.booking.Seat.id()" because "seat" is null
	at com.acme.booking.events.SeatReleasedListener.lambda$onMessage$0(SeatReleasedListener.java:41)
	at java.base/java.util.ArrayList.forEach(ArrayList.java:1596)
	at com.acme.booking.events.SeatReleasedListener.onMessage(SeatReleasedListener.java:40)
	at org.springframework.kafka.listener.KafkaMessageListenerContainer$ListenerConsumer.run(KafkaMessageListenerContainer.java:1296)
	at java.base/java.lang.Thread.run(Thread.java:1583)
2026-12-24T15:05:20.001+07:00  INFO 1 --- [booking] [   scheduling-1] c.a.payment.RefundJob                    : 3 refunds to do
{"@timestamp":"2026-12-24T08:05:31Z","level":"ERROR","message":"Refund failed","stack_trace":"com.acme.payment.RefundException: Refund for booking 902 failed\n\tat com.acme.payment.RefundService.refund(RefundService.java:77)\n\tat com.acme.payment.RefundJob.run(RefundJob.java:31)\nCaused by: java.net.SocketTimeoutException: Read timed out\n\tat java.base/sun.nio.ch.NioSocketImpl.timedRead(NioSocketImpl.java:278)\n\tat okhttp3.internal.http2.Http2Str`

func TestStackTraceFlow(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1100, 760, theme.Dark, 1.25, t.TempDir(), "stacktrace")
	d.click("Stack trace")
	has := func(prefix string) {
		t.Helper()
		if !d.hasLabel(prefix) {
			t.Fatalf("no %q in: %s", prefix, d.labels())
		}
	}

	// Ctrl+V into the empty editor reads the log at once.
	d.clip = traceLog
	d.key("V", key.ModShortcut)
	has("1 stack trace in 29 lines")
	has("SeatRepository.hold SeatRepository.java:38")
	d.click("SeatRepository.hold SeatRepository.java:38")
	if d.clip != "SeatRepository.java:38" {
		t.Fatalf("clicking a line copied %q", d.clip)
	}
	if d.hasLabel("BaseCluster.selectServer") {
		t.Fatal("library lines are not folded")
	}
	d.click("4 library lines")
	has("BaseCluster.selectServer")
	d.click("4 library lines")
	if d.hasLabel("BaseCluster.selectServer") {
		t.Fatal("library lines did not fold again")
	}
	d.key("C", key.ModShortcut|key.ModShift)
	if !strings.HasPrefix(d.clip, "com.mongodb.MongoTimeoutException: Timed out") || !strings.Contains(d.clip, "Wrapped by: com.acme.booking.BookingException") {
		t.Fatalf("short copy: %s", d.clip)
	}
	d.click("Copy all")
	if _, want, _ := strings.Cut(traceLog, "\n\n"); d.clip != strings.ReplaceAll(want, "java.base/", "") {
		t.Fatalf("full copy:\n%s", d.clip)
	}

	// A whole log: the same error twice is one entry, a cut one says so.
	d.clip = traceLog + traceLogMore
	d.key("V", key.ModShortcut)
	has("4 stack traces in 47 lines · 3 different ones · 1 trace only partly read")
	d.key(key.NameDownArrow, 0)
	has("SeatReleasedListener.onMessage SeatReleasedListener.java:40")
	d.click("SocketTimeoutException RefundService.java:77")
	has("RefundJob.run RefundJob.java:31")

	// Naming packages changes what counts as own code, and is remembered.
	d.key("P", key.ModShortcut)
	d.typeText("com.acme.booking")
	d.key(key.NameReturn, 0)
	if p, err := prefs.Load(); err != nil || p.StackTracePackages != "com.acme.booking" {
		t.Fatalf("packages not saved: %+v %v", p, err)
	}
	has("SocketTimeoutException Read timed out")
	d.key("P", key.ModShortcut)
	d.key(key.NameEscape, 0)

	// The text is still there, and editing it reads it again.
	d.click("Original")
	d.selectAllAndType("java.lang.Error: x")
	d.typeText("!")
	d.click("Trace")
	has("Only the name of the exception")
	d.key("E", key.ModShortcut)
	d.selectAllAndType("10:00:01 INFO nothing went wrong here, all is well today and it will be tomorrow")
	has("No Java stack trace in 1 line")
	d.click("Show the text")
	d.clip = traceLog
	d.key("A", key.ModShortcut)
	d.key("V", key.ModShortcut)
	has("1 stack trace in")
	d.click("Clear")
	has("Other log lines around the error are fine")

	// Long logs are read in the background.
	d.clip = strings.Repeat("2026-12-24 15:05:01 INFO nothing to see\n", 5000) + traceLog
	d.key("V", key.ModShortcut|key.ModShift)
	for i := 0; i < 400 && !d.hasLabel("1 stack trace in 5,029 lines"); i++ {
		time.Sleep(5 * time.Millisecond)
		d.settle()
	}
	has("1 stack trace in 5,029 lines")
}
