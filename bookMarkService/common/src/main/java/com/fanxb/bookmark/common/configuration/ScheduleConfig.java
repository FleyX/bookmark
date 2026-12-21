package com.fanxb.bookmark.common.configuration;

import com.fanxb.bookmark.common.factory.CustomThreadFactory;
import jakarta.annotation.PreDestroy;
import lombok.extern.slf4j.Slf4j;
import org.springframework.context.annotation.Configuration;
import org.springframework.scheduling.annotation.SchedulingConfigurer;
import org.springframework.scheduling.config.ScheduledTaskRegistrar;

import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledThreadPoolExecutor;

/**
 * Created with IntelliJ IDEA
 *
 * @author fanxb
 */
@Configuration
@Slf4j
public class ScheduleConfig implements SchedulingConfigurer {

    private final ScheduledExecutorService scheduler = new ScheduledThreadPoolExecutor(5, new CustomThreadFactory("schedule"));

    @Override
    public void configureTasks(ScheduledTaskRegistrar scheduledTaskRegistrar) {
        scheduledTaskRegistrar.setScheduler(scheduler);
        log.info("自定义schedule线程池成功");
    }

    // 启动过程中（例如初始化管理员）失败时，也必须结束这些非守护线程。
    @PreDestroy
    public void shutdown() {
        scheduler.shutdownNow();
    }
}
