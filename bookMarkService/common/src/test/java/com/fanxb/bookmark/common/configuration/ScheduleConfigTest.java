package com.fanxb.bookmark.common.configuration;

import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.scheduling.config.ScheduledTaskRegistrar;

import java.util.concurrent.ScheduledExecutorService;

import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;

/**
 * @author fanxb
 */
class ScheduleConfigTest {

    @Test
    void shutdownStopsRegisteredScheduler() {
        ScheduleConfig config = new ScheduleConfig();
        ScheduledTaskRegistrar registrar = mock(ScheduledTaskRegistrar.class);
        config.configureTasks(registrar);
        ArgumentCaptor<ScheduledExecutorService> scheduler = ArgumentCaptor.forClass(ScheduledExecutorService.class);
        verify(registrar).setScheduler(scheduler.capture());

        config.shutdown();

        assertTrue(scheduler.getValue().isShutdown());
    }
}
