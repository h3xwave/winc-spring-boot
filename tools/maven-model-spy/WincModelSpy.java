package io.winc.spring.model;
import java.io.File;
import java.io.Writer;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.nio.file.StandardOpenOption;

import org.apache.maven.eventspy.AbstractEventSpy;
import org.apache.maven.execution.ExecutionEvent;
import org.apache.maven.model.Model;
import org.apache.maven.model.io.xpp3.MavenXpp3Writer;
import org.apache.maven.project.MavenProject;

public final class WincModelSpy extends AbstractEventSpy {
    @Override
    public void onEvent(Object payload) throws Exception {
        if (!(payload instanceof ExecutionEvent)) {
            return;
        }
        ExecutionEvent event = (ExecutionEvent) payload;
        if (event.getType() != ExecutionEvent.Type.SessionStarted) {
            return;
        }
        String selectedPom = System.getenv("WINC_MAVEN_MODEL_POM");
        String target = System.getenv("WINC_MAVEN_MODEL_DEST");
        if (selectedPom == null || target == null) {
            return;
        }
        Path pom = Paths.get(selectedPom);
        for (MavenProject project : event.getSession().getProjects()) {
            File file = project.getFile();
            if (file != null && Files.isSameFile(pom, file.toPath())) {
                Model model = project.getModel().clone();
                model.setModelEncoding(StandardCharsets.UTF_8.name());
                try (Writer writer = Files.newBufferedWriter(
                        Paths.get(target), StandardCharsets.UTF_8, StandardOpenOption.CREATE_NEW)) {
                    new MavenXpp3Writer().write(writer, model);
                }
                return;
            }
        }
    }
}
